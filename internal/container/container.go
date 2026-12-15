package container

import (
	"sqldelta/internal/config"
	"sqldelta/internal/service"
	apiservice "sqldelta/internal/service/api-service"
	rest "sqldelta/internal/transport/http-rest"
	"sqldelta/internal/transport/http-rest/controller"

	"github.com/gin-gonic/gin"
)

var container *Container

type Container struct {
	Config     *config.Configuration
	ApiService service.APIServiceInterface
	Controller *controller.Controller
	RESTServer *rest.RESTServer
}

func NewContainer(config *config.Configuration) error {
	if container != nil {
		return nil
	}

	apiService := apiservice.NewAPIService()
	controller := controller.NewController(gin.New(), apiService, config)
	rest := rest.NewRESTServer(controller, config)

	container = &Container{
		Config:     config,
		ApiService: apiService,
		Controller: controller,
		RESTServer: rest,
	}
	return nil
}

func GetConfig() *config.Configuration {
	return container.Config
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
