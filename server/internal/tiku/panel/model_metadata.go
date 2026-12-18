package panel

import tiku "github.com/onprs/ByebyeOCS-Tiku"

func enrichDiscoveredModels(items []tiku.DiscoveredModel, vendor string) []tiku.DiscoveredModel {
	return tiku.EnrichDiscoveredModels(items, vendor)
}
