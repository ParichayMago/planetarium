package skyview

import "planetarium/internal/settings"

// Settings are the finder controls as they are now, to be saved.
func (s *Sky) Settings() settings.Settings {
	return settings.Settings{
		Inverted:       s.view.Inverted,
		FieldOn:        s.showField,
		FieldWidths:    s.FieldDiameters(),
		LimitOn:        s.limitOn,
		LimitMagnitude: s.limitMag,
	}
}

// ApplySettings puts the finder controls as they were saved. Widths and the
// magnitude are held within their ranges, as when they are typed. The view's
// direction and zoom, and what is selected, are left as they are.
func (s *Sky) ApplySettings(v settings.Settings) {
	s.view.Inverted = v.Inverted
	s.showField = v.FieldOn
	s.SetFieldDiameters(v.FieldWidths...)
	s.limitOn = v.LimitOn
	s.SetLimitingMagnitude(v.LimitMagnitude)
}
