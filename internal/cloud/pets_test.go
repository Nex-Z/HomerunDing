package cloud

import "testing"

func TestPetProfile(t *testing.T) {
	for _, tc := range []struct{ birth, day, want string }{
		{"2019-06-01", "2022-12-10", "3 岁 7 个月"},
		{"2021-05-01", "2022-12-10", "1 岁 8 个月"},
		{"2021-05-01", "2022-05-01", "1 岁"},
		{"2021-05-01", "2022-04-02", "1 岁"},
		{"2020-02-29", "2021-02-28", "1 岁"},
		{"2022-01-31", "2022-02-28", "1 个月"},
		{"2022-01-31", "2022-02-02", "3 天"},
		{"2022-12-10", "2022-12-10", "1 天"},
		{"2023-01-01", "2022-12-10", ""}, {"", "2022-12-10", ""}, {"invalid", "2022-12-10", ""},
	} {
		p := petProfile(params{"birthdate": tc.birth, "sex": 2, "neuter": 1}, tc.day)
		if p.Age != tc.want || p.Sex != "母" || p.Neuter != "已绝育" || (tc.want == "") != (p.Birthdate == "") {
			t.Errorf("%v: %+v", tc, p)
		}
	}
	if p := petProfile(params{}, "2022-12-10"); p.Sex != "" || p.Neuter != "" {
		t.Fatal("unknown fields")
	}
}
