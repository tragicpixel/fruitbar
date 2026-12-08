// Command orders starts the orders API service.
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
	api, err := service.NewOrdersService(&service.OrdersServiceConfig{DatabaseConnection: connection, Port: 8000, SalesTaxPercent: 0.05})
	if err != nil {
		log.Fatal(err)
		return
	}
	if err := service.Serve(api.Port, api.Router); err != nil {
		log.Fatal(err)
	}
}
