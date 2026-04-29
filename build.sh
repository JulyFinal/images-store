#!/bin/bash

# 配置
IMAGE_NAME="img_store"
TAG="latest"
BIN_DIR="bin"

# 颜色
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m'

mkdir -p $BIN_DIR

echo -e "${GREEN}开始构建多平台镜像并导出为 tar.gz...${NC}"

# 检查 buildx
if ! docker buildx version > /dev/null 2>&1; then
    echo -e "${RED}错误: 未检测到 docker buildx${NC}"
    exit 1
fi

docker buildx create --name mybuilder --use 2>/dev/null || docker buildx use mybuilder

# 定义架构列表
PLATFORMS=("linux/amd64" "linux/arm64")

for PLATFORM in "${PLATFORMS[@]}"; do
    ARCH=$(echo $PLATFORM | cut -d'/' -f2)
    FILE_NAME="${IMAGE_NAME}_${ARCH}.tar.gz"
    
    echo -e "${YELLOW}正在构建 ${PLATFORM} 并导出至 ${BIN_DIR}/${FILE_NAME}...${NC}"
    
    # 构建并导出为 Docker 存档格式，然后通过管道直接压缩
    docker buildx build \
        --platform $PLATFORM \
        -t ${IMAGE_NAME}:${TAG} \
        . \
        --output type=docker,dest=- | gzip > "${BIN_DIR}/${FILE_NAME}"

    if [ $? -eq 0 ]; then
        echo -e "${GREEN}成功导出: ${BIN_DIR}/${FILE_NAME}${NC}"
    else
        echo -e "${RED}构建 ${PLATFORM} 失败${NC}"
    fi
done

# ---------------------------------------------------------
# 本地平台编译
# ---------------------------------------------------------
echo -e "${GREEN}正在生成本地二进制文件...${NC}"
export GOPROXY=https://goproxy.cn,direct
(cd src && go build -o ../bin/img-server main.go)

if [ $? -eq 0 ]; then
    echo -e "${GREEN}本地编译成功: ./bin/img-server${NC}"
else
    echo -e "${RED}本地编译失败${NC}"
fi

echo -e "${YELLOW}--- 所有产物均在 ${BIN_DIR}/ 目录下 ---${NC}"
ls -lh $BIN_DIR
