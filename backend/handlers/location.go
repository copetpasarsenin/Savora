package handlers

import (
	"errors"
	"strings"

	"github.com/saveplate/backend/models"
)

// Bounding box kasar Indonesia: menolak koordinat salah ketik / lat-lon tertukar.
const (
	indoLatMin, indoLatMax = -11.0, 6.0
	indoLonMin, indoLonMax = 94.0, 142.0
)

func invalidCityMessage() string {
	return "Kota tidak valid. Pilih salah satu: " + strings.Join(models.SupportedCities, ", ")
}

// validateCoordinates: lat & lon harus berpasangan (dua-duanya kosong boleh) dan di dalam bbox Indonesia.
func validateCoordinates(lat, lon *float64) error {
	if lat == nil && lon == nil {
		return nil
	}
	if lat == nil || lon == nil {
		return errors.New("Latitude dan longitude harus diisi berpasangan")
	}
	// Bentuk !(a && b) juga menolak NaN.
	if !(*lat >= indoLatMin && *lat <= indoLatMax && *lon >= indoLonMin && *lon <= indoLonMax) {
		return errors.New("Koordinat di luar wilayah Indonesia")
	}
	return nil
}

// sellerLocationSent: true bila salah satu field lokasi UMKM dikirim.
func sellerLocationSent(city string, lat, lon *float64) bool {
	return strings.TrimSpace(city) != "" || lat != nil || lon != nil
}

// normalizeSellerLocation: lokasi UMKM wajib lengkap (kota + lat + lon), jadi profil tidak
// pernah setengah terisi. Mengembalikan kota kanonik.
func normalizeSellerLocation(city string, lat, lon *float64) (string, error) {
	canon, ok := models.NormalizeCity(city)
	if !ok {
		if strings.TrimSpace(city) == "" {
			return "", errors.New("Kota wajib diisi")
		}
		return "", errors.New(invalidCityMessage())
	}
	if lat == nil || lon == nil {
		return "", errors.New("Titik lokasi (latitude & longitude) wajib diisi")
	}
	if err := validateCoordinates(lat, lon); err != nil {
		return "", err
	}
	return canon, nil
}

// normalizeOptionalCity: kosong boleh (kota pembeli opsional); selain itu harus kota yang didukung.
func normalizeOptionalCity(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	canon, ok := models.NormalizeCity(raw)
	if !ok {
		return "", errors.New(invalidCityMessage())
	}
	return canon, nil
}
