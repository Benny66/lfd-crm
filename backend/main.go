package main

import (
	"base-backend/config"
	"base-backend/database"
	"base-backend/middleware"
	"base-backend/router"
	"base-backend/services"
	"log"
	"time"

	"github.com/gin-gonic/gin"
)

// startHaircutCleanup 每天 03:10 物理清理回收站中超 30 天的理发记录。
//
// 不引入 cron 依赖：标准库 time.Ticker 足够，避免在积分有效期变更之前先引入一套调度依赖。
func startHaircutCleanup() {
	go func() {
		run := func() {
			n, err := services.CleanupDeletedHaircutRecords()
			if err != nil {
				log.Printf("[haircut] 回收站清理失败: %v", err)
				return
			}
			if n > 0 {
				log.Printf("[haircut] 回收站清理完成，物理删除 %d 条理发记录", n)
			}
		}
		// 启动后先跑一次，再按天调度
		run()
		for {
			now := time.Now()
			next := time.Date(now.Year(), now.Month(), now.Day(), 3, 10, 0, 0, now.Location())
			if !next.After(now) {
				next = next.Add(24 * time.Hour)
			}
			time.Sleep(time.Until(next))
			run()
		}
	}()
}

func main() {
	// 设置Gin运行模式
	gin.SetMode(config.GlobalConfig.Server.Mode)

	// 初始化数据库
	database.Init()

	// 初始化理发照片存储（本地磁盘 + 预留对象存储接口）
	services.InitHaircutStorage("./uploads")
	startHaircutCleanup()

	// 创建Gin引擎
	r := gin.New()

	// 注册全局中间件
	r.Use(gin.Logger())
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())

	// 注册路由
	router.SetupRouter(r)

	// 启动服务
	addr := ":" + config.GlobalConfig.Server.Port
	log.Printf("LFD CRM 启动成功，监听端口: %s", addr)
	log.Printf("默认管理员账号: admin / admin123")

	if err := r.Run(addr); err != nil {
		log.Fatalf("服务启动失败: %v", err)
	}
}
