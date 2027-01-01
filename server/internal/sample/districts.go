package sample

// last week's completed orders and their change on the week before, in tenths of a percent,
// as on the approved map, with the number of sellers.
var districts = []struct {
	name                              string
	food, foodChange, restaurants     int
	groceries, groceriesChange, shops int
}{
	{"Ang Mo Kio", 15610, 11, 394, 3080, 4, 5},
	{"Bedok", 24000, -6, 330, 3460, -2, 3},
	{"Bishan", 8940, -16, 225, 1870, -5, 4},
	{"Bukit Batok", 11930, -4, 300, 2460, -11, 5},
	{"Bukit Merah", 15740, 7, 397, 2620, 9, 5},
	{"Bukit Panjang", 10420, -7, 262, 2340, 19, 5},
	{"Bukit Timah", 9870, 5, 248, 2980, 7, 5},
	{"Choa Chu Kang", 13760, 9, 347, 2890, -8, 5},
	{"Clementi", 11870, 2, 299, 2120, 8, 4},
	{"Downtown Core", 19860, 31, 501, 1540, -17, 4},
	{"Geylang", 16120, -19, 407, 2380, 5, 5},
	{"Hougang", 15990, -9, 404, 3260, 2, 5},
	{"Jurong East", 12640, 26, 318, 2250, -14, 5},
	{"Jurong West", 18310, 15, 462, 3870, 9, 5},
	{"Kallang", 14220, -5, 359, 2150, 14, 5},
	{"Marine Parade", 8230, 9, 207, 1980, 3, 4},
	{"Novena", 10960, -8, 276, 1940, 16, 4},
	{"Pasir Ris", 17050, -6, 220, 2740, -9, 2},
	{"Punggol", 9655, 18, 180, 3150, 24, 2},
	{"Queenstown", 13050, 12, 329, 2490, 10, 5},
	{"Sembawang", 9340, 8, 235, 2210, 11, 5},
	{"Sengkang", 17240, 22, 435, 3940, 13, 5},
	{"Serangoon", 11280, 3, 284, 2310, 12, 5},
	{"Tampines", 16210, -120, 415, 3710, 7, 3},
	{"Tanglin", 7860, 4, 150, 1730, -6, 2},
	{"Toa Payoh", 13480, 6, 340, 2570, -3, 5},
	{"Woodlands", 15120, 14, 250, 4180, -140, 3},
	{"Yishun", 16880, -12, 426, 3320, 6, 5},
}

// smallDistricts hold every planted story.
var smallDistricts = []string{"Tampines", "Woodlands", "Bedok", "Punggol", "Pasir Ris", "Tanglin"}
