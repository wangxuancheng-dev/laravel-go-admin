package actions

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/features"
	"app/internal/quota"
	"app/internal/tenancy"
	"app/models"
)

var (
	ErrPlanInUse    = errors.New("tenants are on this plan")
	ErrPlanRequired = errors.New("the free plan can't be removed")
)

// PlanInput is what the platform sets on a plan; BasedOn only counts when
// creating one.
type PlanInput struct {
	Slug          string
	Name          string
	BasedOn       string
	StripePrice   string
	PayAmount     int64
	PayCurrency   string
	PayPeriodUnit string
	PayDays       int
	SelfServe     bool
	Sort          int
}

// CreatePlan adds a plan that starts with the features and limits of the plan
// it is based on, and keeps that plan's tier for anything modules add later.
func CreatePlan(ctx context.Context, in PlanInput) (models.Plan, error) {
	base, ok := features.Find(ctx, in.BasedOn)
	if !ok {
		return models.Plan{}, errors.New("unknown plan " + in.BasedOn)
	}
	quota.EnsureLoaded(ctx)
	plan := models.Plan{
		Slug: in.Slug, Name: in.Name, Tier: base.Tier,
		StripePrice: in.StripePrice, SelfServe: in.SelfServe, Sort: in.Sort,
		PayAmount: in.PayAmount, PayCurrency: in.PayCurrency,
		PayPeriodUnit: models.NormalizePayPeriodUnit(in.PayPeriodUnit), PayDays: in.PayDays,
	}
	err := db.Transaction(tenancy.Platform(ctx), func(tx context.Context) error {
		if err := model.Create(tx, &plan); err != nil {
			return err
		}
		if err := features.CopyPlan(tx, base.Slug, plan.Slug); err != nil {
			return err
		}
		return quota.CopyPlan(tx, base.Slug, plan.Slug)
	})
	if err != nil {
		return models.Plan{}, err
	}
	forgetPlans(ctx)
	return plan, nil
}

// UpdatePlan changes how a plan is named, sold and ordered; its slug and tier
// stay.
func UpdatePlan(ctx context.Context, plan *models.Plan, in PlanInput) error {
	if err := model.Update(tenancy.Platform(ctx), plan, db.Values{
		"name": in.Name, "stripe_price": in.StripePrice, "self_serve": in.SelfServe, "sort": in.Sort,
		"pay_amount": in.PayAmount, "pay_currency": in.PayCurrency,
		"pay_period_unit": models.NormalizePayPeriodUnit(in.PayPeriodUnit), "pay_days": in.PayDays,
	}); err != nil {
		return err
	}
	forgetPlans(ctx)
	return nil
}

// DeletePlan removes a plan no tenant is on, with its saved features and
// limits.
func DeletePlan(ctx context.Context, plan models.Plan) error {
	if plan.Slug == models.FreePlan {
		return ErrPlanRequired
	}
	err := db.Transaction(tenancy.Platform(ctx), func(tx context.Context) error {
		used, err := model.Query[models.Tenant]().Where("plan", "=", plan.Slug).Exists(tx)
		if err != nil {
			return err
		}
		if used {
			return ErrPlanInUse
		}
		if _, err := model.Query[models.PlanEntitlement]().Where("plan", "=", plan.Slug).Delete(tx); err != nil {
			return err
		}
		if _, err := model.Query[models.PlanLimit]().Where("plan", "=", plan.Slug).Delete(tx); err != nil {
			return err
		}
		_, err = model.Query[models.Plan]().Where("id", "=", plan.ID).Delete(tx)
		return err
	})
	if err != nil {
		return err
	}
	forgetPlans(ctx)
	return nil
}

func forgetPlans(ctx context.Context) {
	features.Invalidate(ctx)
	quota.Invalidate(ctx)
}
