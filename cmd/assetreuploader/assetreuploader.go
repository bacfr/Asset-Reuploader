package main

import (
	"fmt"
	"log"

	"github.com/kartFr/Asset-Reuploader/internal/app/config"
)

var port = config.Get("port")

func main() {
	client, profile, err := chooseAccount(accountStore(accountDir))
	if err != nil {
		log.Fatal(err)
	}
	if client == nil {
		return
	}
	fmt.Printf("Using profile %s (@%s).\n", profile, client.UserInfo().Username)
	fmt.Println("localhost started on port " + port + ". Waiting to start reuploading.")
	if err := serve(client); err != nil {
		log.Fatal(err)
	}
}
