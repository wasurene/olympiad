package ranking

import (
	"errors"
)

func PlacesV1(score []int) ([]int, error) {
	count := 0
	result := make([]int, len(score))
	if len(score) == 0 {
		return nil, errors.New("Список не может быть пустым")
	}
	for i := range score {
		if score[i] < 0 {
			return nil, errors.New("неверные баллы")
		}
	}

	for i := range score {
		for j := range score {
			if score[i] < score[j] {
				count++
			}
		}
		result[i] = count + 1
		count = 0
	}

	return result, nil
}

func PlacesV2(score []int) ([]int, error) {
	if len(score) == 0 {
		return nil, errors.New("Список не может быть пустым")
	}

	for i := range score {
		if score[i] < 0 {
			return nil, errors.New("неверные баллы")
		}
	}

	distinct := make(map[int]struct{}, len(score))
	for _, v := range score {
		distinct[v] = struct{}{}
	}

	result := make([]int, len(score))
	for i := range score {
		better := 0
		for v := range distinct {
			if v > score[i] {
				better++
			}
		}
		result[i] = better + 1
	}

	return result, nil
}
