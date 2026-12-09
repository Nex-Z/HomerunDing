package cloud

import (
	"context"
	"encoding/json"
	"errors"
)

// These legacy identifiers and values are specific to the domestic CS106.
// The newer properties endpoint uses a different scale.
type Level struct{ Value, Label string }
type Sensor struct {
	Key, Name, Hint, Current string
	Options                  []Level
}
type SensorEdit struct{ Key, Previous, Value string }

var sensors = []Sensor{
	{"DeviceMode", "宠物靠近检测", "调低灵敏度可能让设备更难感知靠近的宠物。请确认猫咪已离开。关闭检测请在官方 App 中操作。", "", []Level{{"0", "关闭"}, {"1", "低档"}, {"2", "默认"}, {"3", "高档"}}},
	{"ThresholdAddLitter", "自动补砂灵敏度", "档位越高，设备补砂越频繁。请根据砂仓的实际余量调整。", "", []Level{{"-30", "最低"}, {"-20", "低"}, {"-10", "较低"}, {"0", "默认"}, {"10", "较高"}, {"20", "高"}}},
	{"Language", "集便箱报满监测", "选择较多或多可增加装便量。请及时检查集便箱，避免装得过满。", "", []Level{{"0", "较少"}, {"1", "默认"}, {"2", "较多"}, {"3", "多"}}},
}

func (s Sensor) label(value string) string {
	for _, o := range s.Options {
		if o.Value == value {
			return o.Label
		}
	}
	return ""
}
func (c *Client) readSensors(ctx context.Context, t string, d *Device) error {
	if !domesticCS106(*d) {
		return nil
	}
	var out []Sensor
	for _, s := range sensors {
		v, err := c.prop(ctx, t, *d, s.Key)
		if errors.Is(err, ErrSession) {
			return err
		}
		n, ok := v.(json.Number)
		if err != nil || !ok || s.label(string(n)) == "" {
			d.Warnings = append(d.Warnings, s.Name+"暂时无法编辑")
			continue
		}
		s.Current = string(n)
		out = append(out, s)
	}
	if len(out) > 0 {
		d.Settings["Sensors"] = out
	}
	return nil
}
func (e SensorEdit) Label(d Device) (string, error) {
	if domesticCS106(d) {
		for _, s := range sensors {
			if e.Key == s.Key && s.label(e.Previous) != "" && s.label(e.Value) != "" && e.Previous != e.Value && !(e.Key == "DeviceMode" && e.Value == "0") {
				return s.Name + " · " + s.label(e.Previous) + " → " + s.label(e.Value), nil
			}
		}
	}
	return "", errors.New("设备或感应档位不支持，请刷新后核对")
}
func (c *Client) ChangeSensor(ctx context.Context, t string, d Device, e SensorEdit) error {
	if _, err := e.Label(d); err != nil {
		return err
	}
	old, err := c.prop(ctx, t, d, e.Key)
	if err != nil {
		return err
	}
	if old != json.Number(e.Previous) {
		return errors.New("当前档位已变化，请刷新后重新选择")
	}
	var r envelope
	if c.post(ctx, "devices/control", t, property(d, e.Key, "PUT", e.Value), &r) != nil || !r.ok() {
		return ErrUncertain
	}
	got, err := c.prop(ctx, t, d, e.Key)
	if err != nil || got != json.Number(e.Value) {
		return ErrUncertain
	}
	return nil
}
