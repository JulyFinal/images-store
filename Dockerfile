FROM docker.1ms.run/golang:1.24-alpine AS builder

WORKDIR /app
# 设置国内代理加速
ENV GOPROXY=https://goproxy.cn,direct
# 复制源码相关文件
COPY src/go.mod src/go.sum ./
RUN go mod download

COPY src/ .
RUN CGO_ENABLED=0 GOOS=linux go build -o img-server main.go

FROM docker.1ms.run/alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /app
COPY --from=builder /app/img-server .
COPY .env.example .env

# 数据卷
VOLUME /app/data

EXPOSE 8080
CMD ["./img-server"]
