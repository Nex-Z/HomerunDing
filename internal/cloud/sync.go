package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"time"
)

type Family struct {
	Profiles []PetProfile
	ID       string
	PetIDs   []string
	Name     string
	Devices  []Device
	Pets     []string
	Warnings []string
}
type Device struct {
	Care                                        []Care
	PlanEditable                                bool
	Settings                                    map[string]any
	AlertKeys                                   []string
	Serial, Category                            string
	Available                                   []string
	Plan                                        json.RawMessage
	Feed                                        map[string]string
	Name, Room, Model, Product, ModelID, Status string
	Alerts, Warnings                            []string
	Margin                                      map[string]*bool
}
type Snapshot struct {
	At       time.Time
	Families []Family
}

func str(p params, k string) string {
	if p[k] == nil {
		return ""
	}
	return fmt.Sprint(p[k])
}
func (c *Client) list(ctx context.Context, token, path string, p params) ([]params, error) {
	var all []params
	for page := 1; page <= 100; page++ {
		p["page"] = page
		p["limit"] = 30
		var r struct {
			List  []params
			Total json.Number
		}
		if err := c.post(ctx, path, token, p, &r); err != nil {
			return nil, err
		}
		if r.List == nil {
			return nil, errors.New(path + " 缺少列表")
		}
		all = append(all, r.List...)
		total, _ := r.Total.Int64()
		if len(r.List) == 0 || total > 0 && int64(len(all)) >= total || total == 0 && len(r.List) < 30 {
			return all, nil
		}
	}
	return nil, errors.New("分页超出上限")
}
func (c *Client) Sync(ctx context.Context, token string) (Snapshot, error) {
	var s Snapshot
	if token == "" {
		return s, ErrSession
	}
	families, err := c.list(ctx, token, "family/list", params{})
	if err != nil {
		return s, err
	}
	for _, f := range families {
		if str(f, "id") == "" {
			return s, errors.New("家庭缺少 ID")
		}
		family := Family{ID: str(f, "id"), Name: str(f, "name")}
		devices, err := c.list(ctx, token, "devices/list", params{"familyId": f["id"]})
		if err != nil {
			return s, err
		}
		for _, row := range devices {
			d := Device{Serial: str(row, "deviceSerial"), Category: str(row, "categ"), Name: str(row, "deviceName"), Room: str(row, "roomName"), Model: str(row, "model"), Product: str(row, "devicesProductId"), ModelID: str(row, "devicesModelId"), Status: str(row, "status")}
			if err := c.details(ctx, token, str(row, "deviceSerial"), &d); err != nil {
				return s, err
			}
			d.Available = d.Actions()
			family.Devices = append(family.Devices, d)
		}
		pets, err := c.list(ctx, token, "petInfo/list", params{"familyId": f["id"]})
		if errors.Is(err, ErrSession) {
			return s, err
		}
		if err != nil {
			family.Warnings = append(family.Warnings, "宠物档案暂不可用 · "+err.Error())
		}
		for _, pet := range pets {
			family.Profiles = append(family.Profiles, petProfile(pet, Today()))
			family.PetIDs = append(family.PetIDs, str(pet, "id"))
			family.Pets = append(family.Pets, str(pet, "nikename"))
		}
		s.Families = append(s.Families, family)
	}
	s.At = time.Now().UTC()
	return s, nil
}
func (c *Client) details(ctx context.Context, token, serial string, d *Device) error {
	if serial == "" {
		d.Warnings = append(d.Warnings, "缺少设备标识")
		return nil
	}
	if err := c.live(ctx, token, d); err != nil {
		return err
	}
	if e := c.care(ctx, token, d); e != nil {
		return e
	}
	c.deviceExtras(ctx, token, d)
	if domesticCS106(*d) || d.Product == "8" && d.ModelID == "3" {
		jobs, err := c.oneTime(ctx, token, *d)
		if errors.Is(err, ErrSession) {
			return err
		}
		if err == nil {
			d.Settings["OneTime"] = jobs
		}
	}
	var alerts struct{ List []params }
	err := c.post(ctx, "devicesExceptionStatus/list", token, params{"deviceSerial": serial}, &alerts)
	if errors.Is(err, ErrSession) {
		return err
	}
	if err != nil || alerts.List == nil {
		d.Warnings = append(d.Warnings, "异常列表暂不可用")
	} else {
		for _, a := range alerts.List {
			d.AlertKeys = append(d.AlertKeys, str(a, "detailsTopKey"))
			msg := str(a, "detailsTopDes")
			if msg == "" {
				msg = str(a, "detailsTopKey")
			}
			d.Alerts = append(d.Alerts, msg)
		}
	}
	if !d.IsBox() {
		return nil
	}
	v, err := c.prop(ctx, token, *d, "LitterMargin")
	if errors.Is(err, ErrSession) {
		return err
	}
	raw, _ := json.Marshal(v)
	if err != nil || json.Unmarshal(raw, &d.Margin) != nil || d.Margin == nil {
		d.Margin = nil
		d.Warnings = append(d.Warnings, "余量暂不可用")
	}
	return nil
}
