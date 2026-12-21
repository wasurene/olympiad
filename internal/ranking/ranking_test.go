package ranking

import "testing"

func TestPlacesV1(t *testing.T) {
	cases := []struct {
		name    string
		input   []int
		want    []int
		wantErr bool
	}{
		{"A", []int{9, 10, 10, 5}, []int{3, 1, 1, 4}, false},
		{"B", []int{0, 0}, []int{1, 1}, false},
		{"C", []int{-1, 7}, nil, true},
		{"пустой", []int{}, nil, true},
		{"один", []int{5}, []int{1}, false},
		{"все равны", []int{7, 7, 7}, []int{1, 1, 1}, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			result, err := PlacesV1(c.input)
			if c.wantErr {
				if err == nil {
					t.Errorf("Ожидали ошибку а получили nil")
				}
				return
			}
			if err != nil {
				t.Errorf("Неожиданная ошибка: %v", err)
				return
			}
			if len(result) != len(c.want) {
				t.Errorf("result: %v, want: %v\n", result, c.want)
				return
			}
			for i := range result {
				if result[i] != c.want[i] {
					t.Errorf("result: %v, want: %v\n", result, c.want)
				}
			}
		})

	}
}

func TestPlacesV2(t *testing.T) {
	cases := []struct {
		name    string
		input   []int
		want    []int
		wantErr bool
	}{
		{"Повтор A", []int{9, 10, 10, 5}, []int{2, 1, 1, 3}, false},
		{"D", []int{7, 7, 8, 3, 8}, []int{2, 2, 1, 3, 1}, false},
		{"B", []int{0, 0}, []int{1, 1}, false},
		{"C", []int{-1, 7}, nil, true},
		{"пустой", []int{}, nil, true},
		{"один", []int{5}, []int{1}, false},
		{"все равны", []int{7, 7, 7}, []int{1, 1, 1}, false},
		{"без повторов", []int{3, 1, 2}, []int{1, 3, 2}, false},
		{"равные в середине", []int{1, 5, 5, 2}, []int{3, 1, 1, 2}, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			result, err := PlacesV2(c.input)
			if c.wantErr {
				if err == nil {
					t.Errorf("Ожидали ошибку а получили nil")
				}
				return
			}

			if err != nil {
				t.Errorf("Неожиданная ошибка: %v", err)
				return
			}

			if len(result) != len(c.want) {
				t.Errorf("result: %v, want: %v\n", result, c.want)
				return
			}

			for i := range result {
				if result[i] != c.want[i] {
					t.Errorf("result: %v, want: %v\n", result, c.want)
					return
				}
			}
		})
	}
}
