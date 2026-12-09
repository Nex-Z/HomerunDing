package cloud

import (
	"context"
	"errors"
	"fmt"
	"strconv"
)

// The domestic app's ruler has 101 positions, spaced five grams apart.
// Pointers distinguish a deliberately selected zero from missing input.
type ToleranceEdit struct{ Previous, Grams *int }

func (e ToleranceEdit) Label(d Device) (string, error) {
	valid := func(n *int) bool { return n != nil && *n >= 0 && *n <= 500 && *n%5 == 0 }
	if !domesticCS106(d) || !valid(e.Previous) || !valid(e.Grams) || *e.Previous == *e.Grams {
		return "", errors.New("请选择新的体重误差，范围为 0 至 500 克，每档 5 克")
	}
	return fmt.Sprintf("体重识别误差 · ±%d → ±%d 克", *e.Previous, *e.Grams), nil
}
func (c *Client) readTolerance(ctx context.Context, t string, d Device) (int, error) {
	var v params
	if err := c.post(ctx, "devicesWeightTolerance/info", t, params{"deviceSerial": d.Serial}, &v); err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(str(v, "weight"))
	if err != nil || n < 0 {
		return 0, errors.New("无法读取体重识别误差")
	}
	return n, nil
}
func (c *Client) ChangeTolerance(ctx context.Context, t string, d Device, e ToleranceEdit) error {
	if _, err := e.Label(d); err != nil {
		return err
	}
	n, err := c.readTolerance(ctx, t, d)
	if err != nil {
		return err
	}
	if n != *e.Previous {
		return errors.New("体重识别误差已变化，请刷新后重新核对")
	}
	if c.post(ctx, "devicesWeightTolerance/update", t, params{"deviceSerial": d.Serial, "weight": *e.Grams}, nil) != nil {
		return ErrUncertain
	}
	n, err = c.readTolerance(ctx, t, d)
	if err != nil || n != *e.Grams {
		return ErrUncertain
	}
	return nil
}
