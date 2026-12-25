// Package region defines the countries and settlement currencies currently
// recognised by the clearing engine. It does not implement payment rails.
package region

import (
	"errors"
	"strings"
)

type Code string

const (
	Nordic        Code = "nordic"
	UnitedStates  Code = "united_states"
	Europe        Code = "europe"
	UnitedKingdom Code = "united_kingdom"
)

var (
	ErrUnsupportedCountry = errors.New("country is not supported")
	ErrCurrencyMismatch   = errors.New("currency does not match the configured country currency")
)

type Country struct {
	Code     string
	Name     string
	Region   Code
	Currency string
}

// Supported countries are intentionally explicit. Adding a country requires
// choosing its ISO 4217 currency and covering it with tests.
var countries = []Country{
	{Code: "DK", Name: "Denmark", Region: Nordic, Currency: "DKK"},
	{Code: "SE", Name: "Sweden", Region: Nordic, Currency: "SEK"},
	{Code: "FI", Name: "Finland", Region: Nordic, Currency: "EUR"},
	{Code: "NO", Name: "Norway", Region: Nordic, Currency: "NOK"},
	{Code: "IS", Name: "Iceland", Region: Nordic, Currency: "ISK"},
	{Code: "US", Name: "United States", Region: UnitedStates, Currency: "USD"},
	{Code: "AT", Name: "Austria", Region: Europe, Currency: "EUR"},
	{Code: "BE", Name: "Belgium", Region: Europe, Currency: "EUR"},
	{Code: "BG", Name: "Bulgaria", Region: Europe, Currency: "EUR"},
	{Code: "HR", Name: "Croatia", Region: Europe, Currency: "EUR"},
	{Code: "CY", Name: "Cyprus", Region: Europe, Currency: "EUR"},
	{Code: "CZ", Name: "Czechia", Region: Europe, Currency: "CZK"},
	{Code: "DE", Name: "Germany", Region: Europe, Currency: "EUR"},
	{Code: "EE", Name: "Estonia", Region: Europe, Currency: "EUR"},
	{Code: "ES", Name: "Spain", Region: Europe, Currency: "EUR"},
	{Code: "FR", Name: "France", Region: Europe, Currency: "EUR"},
	{Code: "GR", Name: "Greece", Region: Europe, Currency: "EUR"},
	{Code: "HU", Name: "Hungary", Region: Europe, Currency: "HUF"},
	{Code: "IE", Name: "Ireland", Region: Europe, Currency: "EUR"},
	{Code: "IT", Name: "Italy", Region: Europe, Currency: "EUR"},
	{Code: "LV", Name: "Latvia", Region: Europe, Currency: "EUR"},
	{Code: "LT", Name: "Lithuania", Region: Europe, Currency: "EUR"},
	{Code: "LU", Name: "Luxembourg", Region: Europe, Currency: "EUR"},
	{Code: "MT", Name: "Malta", Region: Europe, Currency: "EUR"},
	{Code: "NL", Name: "Netherlands", Region: Europe, Currency: "EUR"},
	{Code: "PL", Name: "Poland", Region: Europe, Currency: "PLN"},
	{Code: "PT", Name: "Portugal", Region: Europe, Currency: "EUR"},
	{Code: "RO", Name: "Romania", Region: Europe, Currency: "RON"},
	{Code: "SK", Name: "Slovakia", Region: Europe, Currency: "EUR"},
	{Code: "SI", Name: "Slovenia", Region: Europe, Currency: "EUR"},
	{Code: "GB", Name: "United Kingdom", Region: UnitedKingdom, Currency: "GBP"},
	{Code: "CH", Name: "Switzerland", Region: Europe, Currency: "CHF"},
}

var byCode = func() map[string]Country {
	index := make(map[string]Country, len(countries))
	for _, country := range countries {
		index[country.Code] = country
	}
	return index
}()

// Lookup returns the configured country for a two-letter ISO country code.
func Lookup(countryCode string) (Country, error) {
	country, ok := byCode[strings.ToUpper(strings.TrimSpace(countryCode))]
	if !ok {
		return Country{}, ErrUnsupportedCountry
	}
	return country, nil
}

// Countries returns a copy of the countries configured for a region.
func Countries(code Code) []Country {
	result := make([]Country, 0)
	for _, country := range countries {
		if country.Region == code {
			result = append(result, country)
		}
	}
	return result
}

// ValidateCurrency checks that a supplied ISO currency matches the country's
// configured settlement currency. It does not perform FX conversion.
func ValidateCurrency(countryCode, currency string) error {
	country, err := Lookup(countryCode)
	if err != nil {
		return err
	}
	if strings.ToUpper(strings.TrimSpace(currency)) != country.Currency {
		return ErrCurrencyMismatch
	}
	return nil
}
