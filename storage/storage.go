package storage

import (
	"fmt"
	"img-store/config"
	"img-store/models"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dgraph-io/badger/v3"
)

type Storage struct {
	db              *badger.DB
	queue           chan models.ImageUploadRequest
	ttlRefreshQueue chan string
	cfg             *config.Config
}

func NewStorage(cfg *config.Config) (*Storage, error) {
	opts := badger.DefaultOptions(cfg.DBPath)
	opts.Logger = nil // 减少日志噪音
	db, err := badger.Open(opts)
	if err != nil {
		return nil, err
	}
	s := &Storage{
		db:              db,
		queue:           make(chan models.ImageUploadRequest, 10000), // 较大的缓冲队列
		ttlRefreshQueue: make(chan string, 10000),
		cfg:             cfg,
	}
	go s.worker()
	go s.ttlWorker()
	go s.storageMonitorWorker()
	return s, nil
}

func (s *Storage) worker() {
	for req := range s.queue {
		err := s.db.Update(func(txn *badger.Txn) error {
			// 1. 存储图片主数据 (使用 Entry 以支持 TTL)
			entry := badger.NewEntry([]byte("img:"+req.Name), []byte(req.Base64))
			if s.cfg.ImageTTL > 0 {
				entry.WithTTL(s.cfg.ImageTTL)
			}
			if err := txn.SetEntry(entry); err != nil {
				return err
			}

			// 2. 写入 LRU 时间索引: time:{unix_nano}:{name}
			now := time.Now().UnixNano()
			txn.Set([]byte(fmt.Sprintf("time:%020d:%s", now, req.Name)), []byte{1})

			// 3. 如果有项目信息，建立双向索引
			if req.Project != "" {
				// 索引1: 项目下有哪些图片
				txn.Set([]byte("idx:"+req.Project+":"+req.Name), []byte{1})
				// 索引2: 图片属于哪个项目 (用于删除单个图片时清理索引)
				txn.Set([]byte("meta:"+req.Name), []byte(req.Project))
			}
			return nil
		})
		if err != nil {
			log.Printf("Worker storage error: %v", err)
		}
	}
}

func (s *Storage) Enqueue(req models.ImageUploadRequest) {
	s.queue <- req
}

func (s *Storage) GetImage(name string) (string, error) {
	var val []byte
	err := s.db.View(func(txn *badger.Txn) error {
		item, err := txn.Get([]byte("img:" + name))
		if err != nil {
			return err
		}
		return item.Value(func(v []byte) error {
			val = append([]byte{}, v...)
			return nil
		})
	})

	if err == nil && s.cfg.AutoResetTTL {
		select {
		case s.ttlRefreshQueue <- name:
		default:
			// Queue full, skip refresh to avoid blocking
		}
	}

	return string(val), err
}

func (s *Storage) ttlWorker() {
	for name := range s.ttlRefreshQueue {
		err := s.db.Update(func(txn *badger.Txn) error {
			item, err := txn.Get([]byte("img:" + name))
			if err != nil {
				return err
			}
			val, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}

			// 重新写入以延长 TTL
			entry := badger.NewEntry([]byte("img:"+name), val)
			if s.cfg.ImageTTL > 0 {
				entry.WithTTL(s.cfg.ImageTTL)
			}
			if err := txn.SetEntry(entry); err != nil {
				return err
			}

			// 更新 LRU 时间索引
			now := time.Now().UnixNano()
			return txn.Set([]byte(fmt.Sprintf("time:%020d:%s", now, name)), []byte{1})
		})
		if err != nil {
			log.Printf("TTL worker error for %s: %v", name, err)
		}
	}
}

func (s *Storage) storageMonitorWorker() {
	log.Println("Storage monitor worker started")
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		size, err := dirSize(s.cfg.DBPath)
		if err != nil {
			log.Printf("Storage monitor error calculating dir size: %v", err)
			continue
		}

		maxSizeBytes := s.cfg.MaxStorageGB * 1024 * 1024 * 1024
		if size > maxSizeBytes {
			// Target 80% of max storage when eviction is triggered
			targetSize := int64(float64(maxSizeBytes) * 0.8)
			toEvict := size - targetSize
			log.Printf("Storage limit exceeded (%d > %d). Evicting approximately %d bytes...", size, maxSizeBytes, toEvict)

			if err := s.evictOldest(toEvict); err != nil {
				log.Printf("Eviction error: %v", err)
			}
			// Reclaim space
			s.db.RunValueLogGC(0.5)
		}
	}
}

func (s *Storage) evictOldest(bytesToEvict int64) error {
	var evictedBytes int64
	return s.db.Update(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.Prefix = []byte("time:")
		it := txn.NewIterator(opts)
		defer it.Close()

		for it.Rewind(); it.Valid(); it.Next() {
			item := it.Item()
			key := item.Key()
			keyStr := string(key)

			parts := strings.SplitN(keyStr, ":", 3)
			if len(parts) < 3 {
				continue
			}
			name := parts[2]

			// Get image size to track eviction progress
			imgItem, err := txn.Get([]byte("img:" + name))
			if err == nil {
				evictedBytes += int64(imgItem.ValueSize())
			}

			s.deleteSingle(txn, name)
			txn.Delete(key) // Delete the time index itself

			if evictedBytes >= bytesToEvict {
				break
			}
		}
		return nil
	})
}

func (s *Storage) Delete(req models.DeleteRequest) error {
	return s.db.Update(func(txn *badger.Txn) error {
		// 1. 按名称删除
		for _, name := range req.Names {
			s.deleteSingle(txn, name)
		}

		// 2. 按项目清空
		for _, proj := range req.Projects {
			prefix := []byte("idx:" + proj + ":")
			it := txn.NewIterator(badger.DefaultIteratorOptions)
			for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
				key := it.Item().Key()
				name := string(key[len(prefix):])
				s.deleteSingle(txn, name)
				txn.Delete(key) // 删除索引项自身
			}
			it.Close()
		}
		return nil
	})
}

func (s *Storage) deleteSingle(txn *badger.Txn, name string) {
	// 尝试查找元数据以清理项目索引
	item, err := txn.Get([]byte("meta:" + name))
	if err == nil {
		item.Value(func(v []byte) error {
			proj := string(v)
			txn.Delete([]byte("idx:" + proj + ":" + name))
			return nil
		})
	}
	txn.Delete([]byte("img:" + name))
	txn.Delete([]byte("meta:" + name))
}

func (s *Storage) Close() {
	close(s.queue)
	close(s.ttlRefreshQueue)
	s.db.Close()
}

func dirSize(path string) (int64, error) {
	var size int64
	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			size += info.Size()
		}
		return err
	})
	return size, err
}
