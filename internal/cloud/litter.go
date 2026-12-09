package cloud

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

type LitterEdit struct {
	Previous, Name string
	Custom         bool
}
type LitterCatalog struct {
	Names []string
	Other string
}

func validLitter(s string) bool {
	return s != "" && strings.TrimSpace(s) == s && utf8.RuneCountInString(s) <= 64 && strings.IndexFunc(s, unicode.IsControl) < 0
}
func (e LitterEdit) Label(d Device) (string, error) {
	if !domesticCS106(d) || !validLitter(e.Previous) || !validLitter(e.Name) || e.Name == e.Previous || d.Settings["LitterType"] != e.Previous {
		return "", errors.New("请刷新并重新选择猫砂种类")
	}
	return "猫砂种类 · " + e.Previous + " → " + e.Name, nil
}
func (c *Client) LitterOptions(ctx context.Context, t string, d Device) (*LitterCatalog, error) {
	if !domesticCS106(d) {
		return nil, errors.New("此型号暂不支持更换猫砂记录")
	}
	var data struct {
		List []struct{ Name, NameKey string }
	}
	if err := c.post(ctx, "catDeviceGoods/catLitterTypeList", t, params{"deviceSerial": d.Serial}, &data); err != nil {
		return nil, err
	}
	catalog := &LitterCatalog{}
	for _, item := range data.List {
		// The 'other' entry opens a separate custom-name form in the app.
		if item.NameKey == "catLitterType_other" && validLitter(item.Name) {
			catalog.Other = item.Name
		}
		if strings.HasPrefix(item.NameKey, "catLitterType_title") && validLitter(item.Name) && !slices.Contains(catalog.Names, item.Name) {
			catalog.Names = append(catalog.Names, item.Name)
		}
	}
	if len(catalog.Names) == 0 {
		return nil, errors.New("暂时无法读取可选猫砂，请稍后重试")
	}
	return catalog, nil
}
func (c *Client) readLitter(ctx context.Context, t string, d Device) (string, error) {
	var data struct{ Name string }
	if err := c.post(ctx, "devices/catLitterInfo", t, params{"deviceSerial": d.Serial}, &data); err != nil {
		return "", err
	}
	return data.Name, nil
}
func (c *Client) CheckLitter(ctx context.Context, t string, d Device, e LitterEdit) error {
	if _, err := e.Label(d); err != nil {
		return err
	}
	options, err := c.LitterOptions(ctx, t, d)
	if err != nil {
		return err
	}
	preset := slices.Contains(options.Names, e.Name)
	if e.Custom {
		// Android EditText counts UTF-16 units, including two for supplementary characters.
		if options.Other == "" || e.Name == options.Other || preset || len(utf16.Encode([]rune(e.Name))) > 20 {
			return errors.New("请填写 20 字以内的其他猫砂名称，已有种类请直接选择")
		}
	} else if !preset {
		return errors.New("该猫砂已不在可选列表中，请重新选择")
	}
	old, err := c.readLitter(ctx, t, d)
	if err != nil {
		return err
	}
	if old != e.Previous {
		return errors.New("当前猫砂已变化，请刷新后重新核对")
	}
	return nil
}
func (c *Client) ChangeLitter(ctx context.Context, t string, d Device, e LitterEdit) error {
	if err := c.CheckLitter(ctx, t, d, e); err != nil {
		return err
	}
	if c.post(ctx, "devices/catLitter", t, params{"deviceSerial": d.Serial, "name": e.Name}, nil) != nil {
		return ErrUncertain
	}
	got, err := c.readLitter(ctx, t, d)
	if err != nil || got != e.Name {
		return ErrUncertain
	}
	return nil
}
