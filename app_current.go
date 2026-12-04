package main

import (
	"context"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/livecheck"
	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// CurrentCard is one source on the Current data tab.
type CurrentCard struct {
	Source     livecheck.Source `json:"source"`
	Applicable bool             `json:"applicable"`
	Reason     string           `json:"reason"` // why it does not apply
	// Last is the most recent check, kept between launches (nil = never checked).
	Last *livecheck.Result `json:"last"`
}

// CurrentData is the Current data tab for one organism.
type CurrentData struct {
	// BuiltIn is false for organisms outside the built-in set: their other tabs already show
	// data fetched from the sources, so there is nothing to compare.
	BuiltIn    bool          `json:"builtIn"`
	GatheredAt string        `json:"gatheredAt"`
	Cards      []CurrentCard `json:"cards"`
}

// GetCurrentData returns the cards for an organism. It makes no network request.
func (a *AppService) GetCurrentData(taxonID int64) (CurrentData, error) {
	id, err := model.NewTaxonID(taxonID)
	if err != nil {
		return CurrentData{}, invalid("That is not a valid NCBI taxon ID.")
	}
	out := CurrentData{Cards: []CurrentCard{}}
	p, ok := a.pack.Profile(id)
	if !ok {
		return out, nil
	}
	out.BuiltIn, out.GatheredAt = true, a.pack.GatheredAt()
	last := a.checks.Get(id)
	for _, s := range livecheck.Sources {
		card := CurrentCard{Source: s}
		card.Applicable, card.Reason = livecheck.Applicable(s.Key, p)
		if r, ok := last[s.Key]; ok {
			card.Last = &r
		}
		out.Cards = append(out.Cards, card)
	}
	return out, nil
}

// CheckSource asks one source for its current data on a built-in organism, only because the user
// asked. The built-in data is never changed.
func (a *AppService) CheckSource(ctx context.Context, taxonID int64, source string) (livecheck.Result, error) {
	id, err := model.NewTaxonID(taxonID)
	if err != nil {
		return livecheck.Result{}, invalid("That is not a valid NCBI taxon ID.")
	}
	if !livecheck.Known(source) {
		return livecheck.Result{}, invalid("Unknown data source.")
	}
	p, ok := a.pack.Profile(id)
	if !ok {
		return livecheck.Result{}, invalid("This organism has no built-in data to compare with.")
	}
	if ok, why := livecheck.Applicable(source, p); !ok {
		return livecheck.Result{}, invalid(why)
	}
	res, err := livecheck.Run(a.tagged(ctx, id), a.builder, p, source, time.Now())
	if err != nil {
		return livecheck.Result{}, apiError(err)
	}
	if err := a.checks.Put(id, res); err != nil {
		return res, nil // the result is still valid; it just will not be remembered
	}
	return res, nil
}
