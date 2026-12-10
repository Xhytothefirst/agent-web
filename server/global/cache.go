package global

import (
	"agent-web/server/model"

	"github.com/maypok86/otter/v2"
)

var TaskCache *otter.Cache[string, model.CacheTask]
var DeviceCache *otter.Cache[string, model.DeviceLock]

func InitCache() {
	o := otter.Must(&otter.Options[string, model.CacheTask]{
		MaximumSize: 100,
		//ExpiryCalculator: otter.ExpiryCreating[string, model.CacheTask](1 * time.Second),
	})
	TaskCache = o

	d := otter.Must(&otter.Options[string, model.DeviceLock]{
		MaximumSize: 100,
	})
	DeviceCache = d
}
