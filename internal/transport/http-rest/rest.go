package rest

import (
	"context"
	"net/http"
	"time"

	"sqldelta/internal/config"
	"sqldelta/internal/transport/http-rest/controller"

	"github.com/Jaeun-Choi98/modules/logger"
)

type RESTServer struct {
	server *http.Server
}

func NewRESTServer(controller *controller.Controller, config *config.Configuration) *RESTServer {
	return &RESTServer{
		server: &http.Server{
			Addr: config.RestIp + ":" + config.RestPort,
			// 비교 요청은 스키마 크기에 따라 오래 걸릴 수 있어 WriteTimeout 을 두지 않는다
			ReadTimeout: 5 * time.Second,
			Handler:     controller.Router,
		},
	}
}

func (r *RESTServer) Start() error {
	logger.Infof("[REST] listening on %s", r.server.Addr)
	return r.server.ListenAndServe()
}

func (r *RESTServer) Shutdown(ctx context.Context) error {
	err := r.server.Shutdown(ctx)
	logger.Infoln("[REST] REST goroutine terminated")
	return err
}
