package places

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
)

// OpenDump opens the GeoNames files in dir: the first of cities500.txt,
// cities1000.txt, cities5000.txt, cities15000.txt or cities.txt found, then
// alternateNamesV2.txt (or alternateNames.txt), admin1CodesASCII.txt and
// countryInfo.txt. The caller closes the returned closer.
func OpenDump(dir string) (GeoNamesFiles, io.Closer, error) {
	var opened closers
	open := func(names ...string) (io.Reader, error) {
		for _, n := range names {
			f, err := os.OpenInRoot(dir, n)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			opened = append(opened, f)
			return f, nil
		}
		return nil, fmt.Errorf("places: none of %v in %s", names, dir)
	}

	var files GeoNamesFiles
	var err error
	if files.Cities, err = open("cities500.txt", "cities1000.txt", "cities5000.txt", "cities15000.txt", "cities.txt"); err != nil {
		return GeoNamesFiles{}, nil, errors.Join(err, opened.Close())
	}
	if files.AlternateNames, err = open("alternateNamesV2.txt", "alternateNames.txt"); err != nil {
		return GeoNamesFiles{}, nil, errors.Join(err, opened.Close())
	}
	if files.Admin1, err = open("admin1CodesASCII.txt"); err != nil {
		return GeoNamesFiles{}, nil, errors.Join(err, opened.Close())
	}
	if files.Countries, err = open("countryInfo.txt"); err != nil {
		return GeoNamesFiles{}, nil, errors.Join(err, opened.Close())
	}
	return files, opened, nil
}

type closers []io.Closer

func (c closers) Close() error {
	var errs []error
	for _, cl := range slices.Backward(c) {
		errs = append(errs, cl.Close())
	}
	return errors.Join(errs...)
}
