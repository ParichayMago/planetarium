package skyview

import (
	"planetarium/internal/astro"
	"planetarium/internal/plan"
)

// targetOf names a selection by what identifies it in the catalogues, so it
// can be kept and found again. It is false for what can't be on the list.
func (s *Sky) targetOf(sel selection) (plan.Target, bool) {
	if !s.listable(sel) {
		return plan.Target{}, false
	}
	switch sel.kind {
	case selStar:
		return plan.Target{Kind: plan.KindStar, HR: s.stars[sel.star].HR}, true
	case selMessier:
		return plan.Target{Kind: plan.KindMessier, Messier: s.messier[sel.messier].Number}, true
	case selPlanet:
		return plan.Target{Kind: plan.KindPlanet, Planet: sel.planet.String()}, true
	case selMoon:
		return plan.Target{Kind: plan.KindMoon}, true
	}
	return plan.Target{}, false
}

// selectionOf finds the target in this sky's catalogues.
func (s *Sky) selectionOf(t plan.Target) (selection, bool) {
	switch t.Kind {
	case plan.KindStar:
		for i, st := range s.stars {
			if st.HR == t.HR {
				return selection{kind: selStar, star: i}, true
			}
		}
	case plan.KindMessier:
		for i, m := range s.messier {
			if m.Number == t.Messier {
				return selection{kind: selMessier, messier: i}, true
			}
		}
	case plan.KindPlanet:
		for p := astro.Mercury; p < astro.NumPlanets; p++ {
			if p.String() == t.Planet {
				return selection{kind: selPlanet, planet: p}, true
			}
		}
	case plan.KindMoon:
		return selection{kind: selMoon}, true
	}
	return selection{}, false
}

// Plan is tonight's list and the observing window as they are now, to be kept.
// The place is the caller's to fill in.
func (s *Sky) Plan() plan.Plan {
	p := plan.Plan{Targets: []plan.Target{}}
	for _, sel := range s.tonight {
		if t, ok := s.targetOf(sel); ok {
			p.Targets = append(p.Targets, t)
		}
	}
	if s.window != nil {
		p.Window = &plan.Window{From: s.window.FromText(), To: s.window.ToText()}
	}
	return p
}

// ApplyPlan replaces tonight's list and the observing window with a kept plan.
// Targets this sky has no record of are left out, and the number is returned.
// It doesn't tell the function set with SetOnTonight, since nothing the user
// did changed the list.
func (s *Sky) ApplyPlan(p plan.Plan) (missing int) {
	s.tonight = nil
	for _, t := range p.Targets {
		if sel, ok := s.selectionOf(t); ok && s.tonightIndex(sel) < 0 {
			s.tonight = append(s.tonight, sel)
		} else if !ok {
			missing++
		}
	}
	s.window = nil
	if p.Window != nil {
		if w, err := ParseWindow(p.Window.From, p.Window.To); err == nil {
			s.window = &w
		}
	}
	s.Refresh()
	return missing
}
