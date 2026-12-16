package main

import (
	"context"
	"log"

	"github.com/JeffFaer/inbox-at-home/cmd"
)

func main() {
	if err := cmd.Execute(context.Background()); err != nil {
		log.Fatal(err)
	}
}
