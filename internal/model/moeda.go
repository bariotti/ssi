package model

// Moeda é um código de moeda do padrão ISO 4217 (sigla de 3 letras + nome).
// Persistimos SOMENTE o Codigo (sigla); o Nome é só rótulo de apresentação.
type Moeda struct {
	Codigo string `json:"codigo"` // sigla ISO 4217 (ex.: USD) — é o que se grava
	Nome   string `json:"nome"`   // descrição ISO 4217 (ex.: US Dollar)
}

// Moedas é o domínio de moedas ISO 4217 em circulação (moedas correntes +
// metais preciosos + XDR), ordenado por código. Exclui os "fund codes" não
// usados em liquidação e códigos descontinuados. Ver RN-009 / ADR-006.
var Moedas = []Moeda{
	{"AED", "UAE Dirham"}, {"AFN", "Afghani"}, {"ALL", "Lek"}, {"AMD", "Armenian Dram"},
	{"ANG", "Netherlands Antillean Guilder"}, {"AOA", "Kwanza"}, {"ARS", "Argentine Peso"},
	{"AUD", "Australian Dollar"}, {"AWG", "Aruban Florin"}, {"AZN", "Azerbaijan Manat"},
	{"BAM", "Convertible Mark"}, {"BBD", "Barbados Dollar"}, {"BDT", "Taka"}, {"BGN", "Bulgarian Lev"},
	{"BHD", "Bahraini Dinar"}, {"BIF", "Burundi Franc"}, {"BMD", "Bermudian Dollar"},
	{"BND", "Brunei Dollar"}, {"BOB", "Boliviano"}, {"BRL", "Brazilian Real"}, {"BSD", "Bahamian Dollar"},
	{"BTN", "Ngultrum"}, {"BWP", "Pula"}, {"BYN", "Belarusian Ruble"}, {"BZD", "Belize Dollar"},
	{"CAD", "Canadian Dollar"}, {"CDF", "Congolese Franc"}, {"CHF", "Swiss Franc"},
	{"CLP", "Chilean Peso"}, {"CNY", "Yuan Renminbi"}, {"COP", "Colombian Peso"},
	{"CRC", "Costa Rican Colon"}, {"CUP", "Cuban Peso"}, {"CVE", "Cabo Verde Escudo"},
	{"CZK", "Czech Koruna"}, {"DJF", "Djibouti Franc"}, {"DKK", "Danish Krone"},
	{"DOP", "Dominican Peso"}, {"DZD", "Algerian Dinar"}, {"EGP", "Egyptian Pound"}, {"ERN", "Nakfa"},
	{"ETB", "Ethiopian Birr"}, {"EUR", "Euro"}, {"FJD", "Fiji Dollar"}, {"FKP", "Falkland Islands Pound"},
	{"GBP", "Pound Sterling"}, {"GEL", "Lari"}, {"GHS", "Ghana Cedi"}, {"GIP", "Gibraltar Pound"},
	{"GMD", "Dalasi"}, {"GNF", "Guinean Franc"}, {"GTQ", "Quetzal"}, {"GYD", "Guyana Dollar"},
	{"HKD", "Hong Kong Dollar"}, {"HNL", "Lempira"}, {"HTG", "Gourde"}, {"HUF", "Forint"},
	{"IDR", "Rupiah"}, {"ILS", "New Israeli Sheqel"}, {"INR", "Indian Rupee"}, {"IQD", "Iraqi Dinar"},
	{"IRR", "Iranian Rial"}, {"ISK", "Iceland Krona"}, {"JMD", "Jamaican Dollar"},
	{"JOD", "Jordanian Dinar"}, {"JPY", "Yen"}, {"KES", "Kenyan Shilling"}, {"KGS", "Som"},
	{"KHR", "Riel"}, {"KMF", "Comorian Franc"}, {"KPW", "North Korean Won"}, {"KRW", "Won"},
	{"KWD", "Kuwaiti Dinar"}, {"KYD", "Cayman Islands Dollar"}, {"KZT", "Tenge"}, {"LAK", "Lao Kip"},
	{"LBP", "Lebanese Pound"}, {"LKR", "Sri Lanka Rupee"}, {"LRD", "Liberian Dollar"}, {"LSL", "Loti"},
	{"LYD", "Libyan Dinar"}, {"MAD", "Moroccan Dirham"}, {"MDL", "Moldovan Leu"},
	{"MGA", "Malagasy Ariary"}, {"MKD", "Denar"}, {"MMK", "Kyat"}, {"MNT", "Tugrik"}, {"MOP", "Pataca"},
	{"MRU", "Ouguiya"}, {"MUR", "Mauritius Rupee"}, {"MVR", "Rufiyaa"}, {"MWK", "Malawi Kwacha"},
	{"MXN", "Mexican Peso"}, {"MYR", "Malaysian Ringgit"}, {"MZN", "Mozambique Metical"},
	{"NAD", "Namibia Dollar"}, {"NGN", "Naira"}, {"NIO", "Cordoba Oro"}, {"NOK", "Norwegian Krone"},
	{"NPR", "Nepalese Rupee"}, {"NZD", "New Zealand Dollar"}, {"OMR", "Rial Omani"}, {"PAB", "Balboa"},
	{"PEN", "Sol"}, {"PGK", "Kina"}, {"PHP", "Philippine Peso"}, {"PKR", "Pakistan Rupee"},
	{"PLN", "Zloty"}, {"PYG", "Guarani"}, {"QAR", "Qatari Rial"}, {"RON", "Romanian Leu"},
	{"RSD", "Serbian Dinar"}, {"RUB", "Russian Ruble"}, {"RWF", "Rwanda Franc"}, {"SAR", "Saudi Riyal"},
	{"SBD", "Solomon Islands Dollar"}, {"SCR", "Seychelles Rupee"}, {"SDG", "Sudanese Pound"},
	{"SEK", "Swedish Krona"}, {"SGD", "Singapore Dollar"}, {"SHP", "Saint Helena Pound"},
	{"SLE", "Leone"}, {"SOS", "Somali Shilling"}, {"SRD", "Surinam Dollar"},
	{"SSP", "South Sudanese Pound"}, {"STN", "Dobra"}, {"SVC", "El Salvador Colon"},
	{"SYP", "Syrian Pound"}, {"SZL", "Lilangeni"}, {"THB", "Baht"}, {"TJS", "Somoni"},
	{"TMT", "Turkmenistan New Manat"}, {"TND", "Tunisian Dinar"}, {"TOP", "Pa'anga"},
	{"TRY", "Turkish Lira"}, {"TTD", "Trinidad and Tobago Dollar"}, {"TWD", "New Taiwan Dollar"},
	{"TZS", "Tanzanian Shilling"}, {"UAH", "Hryvnia"}, {"UGX", "Uganda Shilling"}, {"USD", "US Dollar"},
	{"UYU", "Peso Uruguayo"}, {"UZS", "Uzbekistan Sum"}, {"VES", "Bolivar Soberano"}, {"VND", "Dong"},
	{"VUV", "Vatu"}, {"WST", "Tala"}, {"XAF", "CFA Franc BEAC"}, {"XAG", "Silver (ounce)"},
	{"XAU", "Gold (ounce)"}, {"XCD", "East Caribbean Dollar"}, {"XDR", "SDR (Special Drawing Right)"},
	{"XOF", "CFA Franc BCEAO"}, {"XPD", "Palladium (ounce)"}, {"XPF", "CFP Franc"},
	{"XPT", "Platinum (ounce)"}, {"YER", "Yemeni Rial"}, {"ZAR", "Rand"}, {"ZMW", "Zambian Kwacha"},
	{"ZWG", "Zimbabwe Gold"},
}

var moedaSet = func() map[string]bool {
	m := make(map[string]bool, len(Moedas))
	for _, mo := range Moedas {
		m[mo.Codigo] = true
	}
	return m
}()

// MoedaValida informa se a sigla pertence ao domínio ISO 4217 carregado.
func MoedaValida(c string) bool { return moedaSet[c] }
