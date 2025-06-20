package main

import (
	"context"
	"flag"
	"fmt"
	"go-echo-template/internal/config"
	"go-echo-template/internal/handler"
	"go-echo-template/internal/middleware"
	"go-echo-template/pkg/logger"
	"go-echo-template/pkg/request"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/gommon/log"
)

var (
	VERSION    = "0.0.1"
	BUILD_TIME = "2025-05-10T00:00:00Z"
)

var configPath string

func init() {
	// -c <config file path, default is ./config.yaml>
	flag.StringVar(&configPath, "c", "config.yaml", "config file path")

	flag.Usage = func() {
		fmt.Printf("go-echo-template version: %s, build time: %s\n", VERSION, BUILD_TIME)
		flag.PrintDefaults()
	}

	flag.Parse()

	if err := config.InitConfig(configPath); err != nil {
		logger.Fatalf("init config failed: %v", err)
	}

	// init logger
	logger.InitLogger(&logger.LoggerCfg{
		EnableFile: config.Cfg.Log.EnableFile,
		LogLevel:   config.Cfg.Log.Level,
		LogPath:    config.Cfg.Log.FilePath,
	})

	// init http default client
	request.InitDefaultHTTPClient(&request.HTTPClientConfig{
		Timeout:      time.Duration(config.Cfg.HTTPClient.Timeout) * time.Second,
		Proxy:        config.Cfg.HTTPClient.Proxy,
		FollowDirect: true,
	})

	fmt.Printf("config: %+v\n", config.Cfg)
}

func StartServer() {
	// setup echo server
	e := echo.New()
	e.Logger.SetLevel(log.INFO)

	// register middlewares
	middleware.RegisterMiddleware(e)

	// register handlers
	handler.RegisterHandlers(e)

	// graceful shutdown
	// listen exit signal
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	address := fmt.Sprintf("%s:%d", config.Cfg.Server.Host, config.Cfg.Server.Port)

	// start server
	go func() {
		if err := e.Start(address); err != nil && err != http.ErrServerClosed {
			e.Logger.Fatal("shutting down the server")
		}
		stop()
	}()

	// wait for interrupt signal to gracefully shut down the server with a timeout of 10 seconds.
	<-signalCtx.Done()
	logger.Infof("shutting down the server gracefully...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := e.Shutdown(ctx); err != nil {
		e.Logger.Fatal(err)
	}
}

func main() {

	// start server
	StartServer()

}
