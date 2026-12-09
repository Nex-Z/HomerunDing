package cloud

import (
	"fmt"
	"time"
)

type PetProfile struct {
	Breed, WeightGrams, Birthdate, Age, Sex, Neuter string
}

func petProfile(p params, day string) PetProfile {
	profile := PetProfile{
		Breed: str(p, "varietyName"), WeightGrams: str(p, "weight"),
		Sex:    map[string]string{"1": "公", "2": "母"}[str(p, "sex")],
		Neuter: map[string]string{"1": "已绝育", "2": "未绝育"}[str(p, "neuter")],
	}
	birth, e := time.Parse(time.DateOnly, str(p, "birthdate"))
	today, err := time.Parse(time.DateOnly, day)
	if e != nil || err != nil || birth.After(today) || birth.Year() < 1 {
		return profile
	}
	profile.Birthdate = birth.Format(time.DateOnly)
	// The domestic app counts the birth date as day one, then rounds
	// partial calendar months up. Clamp anniversaries at month end.
	months := (today.Year()-birth.Year())*12 + int(today.Month()-birth.Month())
	last := time.Date(today.Year(), today.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	delta := today.Day() - min(birth.Day(), last)
	if months == 0 || months == 1 && delta < 0 {
		profile.Age = fmt.Sprintf("%d 天", int(today.Sub(birth).Hours()/24)+1)
		return profile
	}
	if delta > 0 {
		months++
	}
	switch {
	case months < 12:
		profile.Age = fmt.Sprintf("%d 个月", months)
	case months%12 == 0:
		profile.Age = fmt.Sprintf("%d 岁", months/12)
	default:
		profile.Age = fmt.Sprintf("%d 岁 %d 个月", months/12, months%12)
	}
	return profile
}
