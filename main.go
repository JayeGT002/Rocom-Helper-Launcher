package main

import (
	"log"

	"github.com/egoist/mygo"
)

func main() {
	mygo.Bind(&Launcher{})
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "Rocom Helper Launcher",
			URL:             "/",
			Width:           640,
			Height:          400,
			MinWidth:        540,
			MinHeight:       340,
			UseContentSize:  true,
			BackgroundColor: "#ffffff",
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
