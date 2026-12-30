package entities

func pests() batch {
	return batch{
		kinds:   map[string]*species{"Endermite": newEndermite()},
		flights: map[string]*flight{"ThrownEnderpearl": endermitePearl()},
		alters: func(s *Entities, kinds map[string]*species) {
			altersEnderman(s, kinds["Enderman"])
			altersSlime(kinds["Slime"])
			altersSpider(kinds["Spider"])
			kinds["Silverfish"] = newSilverfish(newSilverfishHomes(s.data))
			kinds["MagmaCube"] = newMagmaCube(kinds["Slime"])
			all, err := s.readSulfurTraits()
			if err != nil {
				s.warn(err)
			}
			kinds["SulfurCube"] = newSulfurCube(all)
		},
	}
}
