// Command products starts the products API service.
package main

import (
	"github.com/tragicpixel/fruitbar/pkg/service"
	"github.com/tragicpixel/fruitbar/pkg/utils/log"
)

func main() {
	connection, err := service.StartupConfig()
	if err != nil {
		log.Fatal(err)
		return
	}
	api, err := service.NewProductsService(&service.ProductsServiceConfig{DatabaseConnection: connection, Port: 8002})
	if err != nil {
		log.Fatal(err)
		return
	}
	if err := service.Serve(api.Port, api.Router); err != nil {
		log.Fatal(err)
	}
}
