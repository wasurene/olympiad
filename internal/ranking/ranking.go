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
