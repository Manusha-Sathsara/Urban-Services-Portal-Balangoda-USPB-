package garbagefee

import "strings"

func floatPtr(f float64) *float64 {
	return &f
}

// GazettedBusinessCategories contains the 35 official categories established by Balangoda Urban Council
var GazettedBusinessCategories = []BusinessCategory{
	{ID: 1, EnglishName: "Guest Houses", SinhalaName: "ගෙස්ට් හවුස්", Price: floatPtr(6000), FormattedPrice: "6,000"},
	{ID: 2, EnglishName: "Hotels", SinhalaName: "හෝටල්", Price: floatPtr(6000), FormattedPrice: "6,000"},
	{ID: 3, EnglishName: "Bakeries", SinhalaName: "බේකරි", Price: floatPtr(6500), FormattedPrice: "6,500"},
	{ID: 4, EnglishName: "Clothing Stores", SinhalaName: "රෙදි කඩ", Price: floatPtr(6500), FormattedPrice: "6,500"},
	{ID: 5, EnglishName: "Rice Shops, Restaurants, Tea & Coffee Shops", SinhalaName: "බත් කඩ, ආපනශාලා, තේ කඩ, කෝපි කඩ", Price: floatPtr(3600), FormattedPrice: "3,600"},
	{ID: 6, EnglishName: "Dining Establishments", SinhalaName: "භෝජනාගාර", Price: floatPtr(6000), FormattedPrice: "6,000"},
	{ID: 7, EnglishName: "Supermarkets", SinhalaName: "සුපිරි වෙළඳසැල්", Price: floatPtr(15600), FormattedPrice: "15,600"},
	{ID: 8, EnglishName: "Retail Shops", SinhalaName: "සිල්ලර කඩ", Price: floatPtr(2500), FormattedPrice: "2,500"},
	{ID: 9, EnglishName: "Salons & Beauty Parlours", SinhalaName: "සැලූන් / රූපලාවන්‍යාගාර", Price: floatPtr(3500), FormattedPrice: "3,500"},
	{ID: 10, EnglishName: "Rice Mills", SinhalaName: "වී මෝල්", Price: floatPtr(4000), FormattedPrice: "4,000"},
	{ID: 11, EnglishName: "Private Tuition Classes", SinhalaName: "පෞද්ගලික පන්ති", Price: floatPtr(10000), FormattedPrice: "10,000"},
	{ID: 12, EnglishName: "Wholesale Businesses", SinhalaName: "තොග වෙළෙඳාම", Price: floatPtr(10000), FormattedPrice: "10,000"},
	{ID: 13, EnglishName: "Hardware Stores", SinhalaName: "හාඩ්වෙයාර්", Price: floatPtr(10000), FormattedPrice: "10,000"},
	{ID: 14, EnglishName: "General / Mixed Trading", SinhalaName: "මිශ්‍ර වෙළෙඳාම", Price: nil, FormattedPrice: "—"},
	{ID: 15, EnglishName: "Farm Shops", SinhalaName: "ෆාම් ෂොප්", Price: nil, FormattedPrice: "—"},
	{ID: 16, EnglishName: "Footwear Stores", SinhalaName: "පාවහන් අලෙවිය", Price: nil, FormattedPrice: "—"},
	{ID: 17, EnglishName: "Tyre Service Centres", SinhalaName: "ටයර් සර්විස්", Price: nil, FormattedPrice: "—"},
	{ID: 18, EnglishName: "Printing Services", SinhalaName: "මුද්‍රණ කටයුතු", Price: nil, FormattedPrice: "—"},
	{ID: 19, EnglishName: "Liquor Stores", SinhalaName: "සුරාසැල්", Price: nil, FormattedPrice: "—"},
	{ID: 20, EnglishName: "Vegetable & Fruit Shops", SinhalaName: "එළවළු / පලතුරු අලෙවිය", Price: nil, FormattedPrice: "—"},
	{ID: 21, EnglishName: "Animal Feed Stores", SinhalaName: "සත්ව ආහාර අලෙවිය", Price: nil, FormattedPrice: "—"},
	{ID: 22, EnglishName: "Fancy Goods Stores", SinhalaName: "විසිතුරු භාණ්ඩ", Price: nil, FormattedPrice: "—"},
	{ID: 23, EnglishName: "Betel Leaf Trading", SinhalaName: "බුලත් වෙළෙඳාම", Price: nil, FormattedPrice: "—"},
	{ID: 24, EnglishName: "Lubricant Sales", SinhalaName: "ලිහිසි තෙල්", Price: nil, FormattedPrice: "—"},
	{ID: 25, EnglishName: "Private Hospitals & Laboratories", SinhalaName: "පෞද්ගලික රෝහල් / රසායනාගාර", Price: nil, FormattedPrice: "—"},
	{ID: 26, EnglishName: "General & Life Insurance Businesses", SinhalaName: "සාමාන්‍ය හා ජීවිත රක්ෂණ ව්‍යාපාර කටයුතු", Price: nil, FormattedPrice: "—"},
	{ID: 27, EnglishName: "Gem Shops", SinhalaName: "මැණික් කඩ", Price: nil, FormattedPrice: "—"},
	{ID: 28, EnglishName: "Pharmacies", SinhalaName: "බෙහෙත් වෙළඳසැල්", Price: nil, FormattedPrice: "—"},
	{ID: 29, EnglishName: "Stationery Shops", SinhalaName: "ලිපි ද්‍රව්‍ය අලෙවිය", Price: nil, FormattedPrice: "—"},
	{ID: 30, EnglishName: "Function Halls", SinhalaName: "උත්සව ශාලා", Price: nil, FormattedPrice: "—"},
	{ID: 31, EnglishName: "Vehicle Repair Services", SinhalaName: "වාහන අලුත්වැඩියා", Price: nil, FormattedPrice: "—"},
	{ID: 32, EnglishName: "Vehicle Spare Parts Stores", SinhalaName: "වාහන අමතර කොටස් විකිණීම", Price: nil, FormattedPrice: "—"},
	{ID: 33, EnglishName: "Photography Studios", SinhalaName: "ස්ටුඩියෝ", Price: nil, FormattedPrice: "—"},
	{ID: 34, EnglishName: "Cattle Slaughterhouses", SinhalaName: "ගව ඝාතකාගාර", Price: nil, FormattedPrice: "—"},
	{ID: 35, EnglishName: "Goat Meat & Beef Shops", SinhalaName: "එළු මස් / ගව මස් විකිණීම", Price: nil, FormattedPrice: "—"},
}

// FindCategoryByID looks up a business category by its 1-based ID
func FindCategoryByID(id int) *BusinessCategory {
	for _, c := range GazettedBusinessCategories {
		if c.ID == id {
			return &c
		}
	}
	return nil
}

// FindCategoryByName looks up a category by English or Sinhala name
func FindCategoryByName(name string) *BusinessCategory {
	norm := strings.TrimSpace(strings.ToLower(name))
	for _, c := range GazettedBusinessCategories {
		if strings.ToLower(c.EnglishName) == norm || strings.ToLower(c.SinhalaName) == norm {
			return &c
		}
	}
	return nil
}
