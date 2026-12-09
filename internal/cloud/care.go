package cloud

import (
	"context"
	"errors"
	"strconv"
)

type Care struct{ Name, Last, Days, Interval string }

func (c *Client) care(ctx context.Context, t string, d *Device) error {
	if !d.IsBox() && !d.IsFeeder() {
		return nil
	}
	if d.IsBox() {
		var litter params
		err := c.post(ctx, "devices/catLitterInfo", t, params{"deviceSerial": d.Serial}, &litter)
		if errors.Is(err, ErrSession) {
			return err
		}
		d.Settings["LitterType"] = str(litter, "name")
		var tolerance params
		err = c.post(ctx, "devicesWeightTolerance/info", t, params{"deviceSerial": d.Serial}, &tolerance)
		if errors.Is(err, ErrSession) {
			return err
		}
		if grams, e := strconv.Atoi(str(tolerance, "weight")); err == nil && e == nil && grams >= 0 {
			d.Settings["WeightTolerance"] = grams
		}
	}
	var r struct{ List []params }
	err := c.post(ctx, "devicesMaintenance/list", t, params{"deviceSerial": d.Serial, "devicesProductId": d.Product}, &r)
	if errors.Is(err, ErrSession) {
		return err
	}
	if err != nil || r.List == nil {
		d.Warnings = append(d.Warnings, "维护记录暂不可用")
		return nil
	}
	names := map[string]string{"message_grainBucketCleaning": "清洗粮桶", "message_InfraredWipingOfGrainOutlet": "擦拭出粮口镜片", "message_sandSiloCleaning": "清洗砂仓", "message_toiletCleaning": "清洗集便箱", "message_infraredWiping": "擦拭监测镜片"}
	for _, x := range r.List {
		name := names[str(x, "eventKey")]
		if name == "" {
			name = "设备维护"
		}
		d.Care = append(d.Care, Care{name, str(x, "resetDate"), str(x, "useDays"), str(x, "days")})
	}
	return nil
}
