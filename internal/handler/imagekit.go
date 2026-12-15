package handler

import (
	"github.com/imagekit-developer/imagekit-go/v2"
	"github.com/imagekit-developer/imagekit-go/v2/option"
)

func (d Deps) imageKit() *imagekit.Client {
	client := imagekit.NewClient(
		option.WithPrivateKey(d.Config.ImageKit.PrivateKey),
	)
	return &client
}
