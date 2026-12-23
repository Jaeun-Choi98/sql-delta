package container

import (
	"sqldelta/internal/config"
	"sqldelta/internal/infra/cache"
	"sqldelta/internal/repository/repo/tibero"
	userstore "sqldelta/internal/repository/user-store"
	"sqldelta/internal/service"
	apiservice "sqldelta/internal/service/api-service"
	authservice "sqldelta/internal/service/auth-service"
	rest "sqldelta/internal/transport/http-rest"
	"sqldelta/internal/transport/http-rest/controller"

	"github.com/Jaeun-Choi98/modules/logger"
	"github.com/gin-gonic/gin"
)

var container *Container

type Container struct {
	Config      *config.Configuration
	Cache       *cache.Cache
	ApiService  service.APIServiceInterface
	AuthService *authservice.AuthService
	Controller  *controller.Controller
	RESTServer  *rest.RESTServer
}

func NewContainer(cfg *config.Configuration) error {
	if container != nil {
		return nil
	}

	tibero.Configure(cfg.Tibero)

	auth, err := config.LoadAuth()
	if err != nil {
		return err
	}
	store, err := userstore.NewUserStore(cfg)
	if err != nil {
		return err
	}
	logger.Infof("[Container] storage mode: %s, data: %s", cfg.StorageMode, cfg.DataDir)
	authService, err := authservice.NewAuthService(auth, store, cfg.SessionTTL)
	if err != nil {
		return err
	}

	cache := cache.NewCache()
	apiService := apiservice.NewAPIService(cache)
	controller := controller.NewController(gin.New(), apiService, authService, cfg)
	rest := rest.NewRESTServer(controller, cfg)

	container = &Container{
		Config:      cfg,
		Cache:       cache,
		ApiService:  apiService,
		AuthService: authService,
		Controller:  controller,
		RESTServer:  rest,
	}
	return nil
}

func GetConfig() *config.Configuration {
	return container.Config
}

func GetCache() *cache.Cache {
	return container.Cache
}

func GetApiService() service.APIServiceInterface {
	return container.ApiService
}

func GetRESTServer() *rest.RESTServer {
	return container.RESTServer
}

func DelContainer() {
	container = nil
}
