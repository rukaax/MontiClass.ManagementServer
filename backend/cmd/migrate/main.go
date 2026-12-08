package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"monticlass/backend/internal/config"
)

// 不依赖 psql 的迁移执行器：按文件名顺序跑完 migrations/*.sql。
// 所有脚本都是幂等的，可以反复执行。
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("配置错误: %v", err)
	}

	dir := "./migrations"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil || len(files) == 0 {
		log.Fatalf("在 %s 下没找到 .sql 文件", dir)
	}
	sort.Strings(files)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// 简单查询协议才允许一次执行多条语句
	cc, err := pgx.ParseConfig(cfg.PgURL)
	if err != nil {
		log.Fatalf("连接串解析失败: %v", err)
	}
	cc.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	conn, err := pgx.ConnectConfig(ctx, cc)
	if err != nil {
		log.Fatalf("连接数据库失败: %v", err)
	}
	defer conn.Close(ctx)

	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			log.Fatalf("读取 %s 失败: %v", f, err)
		}
		if strings.TrimSpace(string(body)) == "" {
			continue
		}
		start := time.Now()
		if _, err := conn.Exec(ctx, string(body)); err != nil {
			log.Fatalf("执行 %s 失败: %v", filepath.Base(f), err)
		}
		fmt.Printf("✓ %-32s %5dms\n", filepath.Base(f), time.Since(start).Milliseconds())
	}
	fmt.Println("迁移完成")
}
