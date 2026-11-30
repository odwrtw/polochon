package tmdb

import (
	"context"
	"log"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	polochon "github.com/odwrtw/polochon/lib"
	"github.com/ryanbradynd05/go-tmdb"
)

// Fake TmDB pointer to run the tests
var mockTmdb = &TmDB{log: slog.Default()}

func TestTmdbInvalidMovieArgument(t *testing.T) {
	m := polochon.NewShowEpisode(polochon.ShowConfig{})
	err := mockTmdb.GetDetails(context.Background(), m)
	if err != ErrInvalidArgument {
		log.Fatalf("Got %q, expected %q", err, ErrInvalidArgument)
	}
}

func TestTmdbMissingArgument(t *testing.T) {
	tm := &TmDB{}
	err := tm.Init(nil, slog.Default())
	if err != ErrMissingArgument {
		log.Fatalf("Got %q, expected %q", err, ErrMissingArgument)
	}
}

func TestTmdbSearchByTitleArguments(t *testing.T) {
	m := polochon.NewMovie(polochon.MovieConfig{})

	tmdbSearchMovie = func(_ *tmdb.TMDb, _ string, _ map[string]string) (*tmdb.MovieSearchResults, error) {
		return &tmdb.MovieSearchResults{}, nil
	}

	// No movie title should produce an error
	err := mockTmdb.searchByTitle(m)
	if err != ErrNoMovieTitle {
		log.Fatalf("Got %q, expected %q", err, ErrNoMovieTitle)
	}

	// Nothing to do if the id is already found
	m.Title = "Matrix"
	m.TmdbID = 12345
	err = mockTmdb.searchByTitle(m)
	if err != nil {
		log.Fatal("Search the Tmdb ID of movie with a tmdb ID should not produce an error", err)
	}
}

func TestTmdbSearchByTitle(t *testing.T) {
	for _, tc := range []struct {
		name     string
		title    string
		results  []tmdb.MovieShort
		expected int
	}{
		{
			name:  "closest localized title",
			title: "Matrix",
			results: []tmdb.MovieShort{
				{Title: "The Simpsons", ID: 1000},
				{Title: "The Matrix", ID: 2000},
				{Title: "Titanic", ID: 3000},
			},
			expected: 2000,
		},
		{
			// Real TMDB results for "Le Prenom" with no year: the closest
			// localized title is "The First Name", a 2023 movie.
			name:  "original title without accents",
			title: "Le Prenom",
			results: []tmdb.MovieShort{
				{Title: "What's in a Name", OriginalTitle: "Le Prénom", ID: 112198},
				{Title: "Le Prénom: Haifa theater", OriginalTitle: "שם פרטי: תיאטרון חיפה", ID: 1580760},
				{Title: "The First Name", OriginalTitle: "Le Prénom", ID: 1399511},
				{Title: "Le Prénom : la pièce de théâtre", OriginalTitle: "Le Prénom : la pièce de théâtre", ID: 355014},
			},
			expected: 112198,
		},
		{
			name:  "original title without punctuation",
			title: "Anatomie d une chute",
			results: []tmdb.MovieShort{
				{Title: "Anatomy", OriginalTitle: "Anatomie", ID: 1},
				{Title: "Anatomy of a Fall", OriginalTitle: "Anatomie d'une chute", ID: 915935},
			},
			expected: 915935,
		},
		{
			name:  "titles longer than 100 characters",
			title: strings.Repeat("a", 120),
			results: []tmdb.MovieShort{
				{Title: strings.Repeat("b", 120), ID: 1},
			},
			expected: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmdbSearchMovie = func(_ *tmdb.TMDb, _ string, _ map[string]string) (*tmdb.MovieSearchResults, error) {
				return &tmdb.MovieSearchResults{Results: tc.results}, nil
			}

			m := &polochon.Movie{Title: tc.title}
			if err := mockTmdb.searchByTitle(m); err != nil {
				t.Fatal(err)
			}

			if m.TmdbID != tc.expected {
				t.Errorf("got tmdb id %d, expected %d", m.TmdbID, tc.expected)
			}
		})
	}
}

func TestFoldTitle(t *testing.T) {
	for _, tc := range []struct {
		in, expected string
	}{
		{"Le Dîner de cons", "le diner de cons"},
		{"Le.Diner.de.Cons", "le diner de cons"},
		{"Astérix & Obélix : L'Empire du Milieu", "asterix obelix l empire du milieu"},
		{"OSS 117: Le Caire, nid d'espions", "oss 117 le caire nid d espions"},
		{"", ""},
	} {
		if got := foldTitle(tc.in); got != tc.expected {
			t.Errorf("foldTitle(%q) = %q, expected %q", tc.in, got, tc.expected)
		}
	}
}

func TestTmdbSearchByTitleNoResult(t *testing.T) {
	m := &polochon.Movie{Title: "Matrix"}

	tmdbSearchMovie = func(_ *tmdb.TMDb, _ string, _ map[string]string) (*tmdb.MovieSearchResults, error) {
		return &tmdb.MovieSearchResults{Results: []tmdb.MovieShort{}}, nil
	}

	err := mockTmdb.searchByTitle(m)
	if err != ErrNoMovieFound {
		log.Fatalf("Got %q, expected %q", err, ErrNoMovieFound)
	}
}

func TestTmdbSearchByImdbIDArguments(t *testing.T) {
	m := polochon.NewMovie(polochon.MovieConfig{})

	tmdbSearchByImdbID = func(_ *tmdb.TMDb, _, _ string, _ map[string]string) (*tmdb.FindResults, error) {
		return &tmdb.FindResults{}, nil
	}

	// No movie title should produce an error
	err := mockTmdb.searchByImdbID(m)
	if err != ErrNoMovieImDBID {
		log.Fatalf("Got %q, expected %q", err, ErrNoMovieImDBID)
	}

	// Nothing to do if the id is already found
	m.ImdbID = "tt0133093"
	m.TmdbID = 12345
	err = mockTmdb.searchByImdbID(m)
	if err != nil {
		log.Fatal("Search the Tmdb ID of movie with a tmdb ID should not produce an error", err)
	}
}

func TestTmdbSearchByImdbIDNoResults(t *testing.T) {
	m := &polochon.Movie{ImdbID: "tt0133093"}

	tmdbSearchByImdbID = func(_ *tmdb.TMDb, _, _ string, _ map[string]string) (*tmdb.FindResults, error) {
		return &tmdb.FindResults{}, nil
	}

	err := mockTmdb.searchByImdbID(m)
	if err != ErrNoMovieFound {
		log.Fatalf("Got %q, expected %q", err, ErrNoMovieFound)
	}
}

func TestTmdbSearchByImdbID(t *testing.T) {
	m := &polochon.Movie{ImdbID: "tt0133093"}

	tmdbSearchByImdbID = func(_ *tmdb.TMDb, _, _ string, _ map[string]string) (*tmdb.FindResults, error) {
		return &tmdb.FindResults{
			MovieResults: []tmdb.MovieShort{
				{Title: "The Matrix", ID: 1000},
			},
		}, nil
	}

	err := mockTmdb.searchByImdbID(m)
	if err != nil {
		log.Fatalf("Expected no error, got %q", err)
	}

	if m.TmdbID != 1000 {
		t.Errorf("Failed to find tmdb id, expected 1000, got %d", m.TmdbID)
	}
}

func TestTmdbFailedToGetDetails(t *testing.T) {
	m := &polochon.Movie{Title: "The Matrix", ImdbID: "tt0133093"}

	tmdbSearchByImdbID = func(_ *tmdb.TMDb, _, _ string, _ map[string]string) (*tmdb.FindResults, error) {
		return &tmdb.FindResults{}, nil
	}

	tmdbSearchMovie = func(_ *tmdb.TMDb, _ string, _ map[string]string) (*tmdb.MovieSearchResults, error) {
		return &tmdb.MovieSearchResults{Results: []tmdb.MovieShort{}}, nil
	}

	err := mockTmdb.GetDetails(context.Background(), m)
	if err != ErrFailedToGetDetails {
		log.Fatalf("Got %q, expected %q", err, ErrFailedToGetDetails)
	}
}

func TestTmdbGetDetails(t *testing.T) {
	m := &polochon.Movie{TmdbID: 603}
	tm := &TmDB{}

	tmdbGetMovieInfo = func(_ *tmdb.TMDb, _ int, _ map[string]string) (*tmdb.Movie, error) {
		return &tmdb.Movie{
			ID:               603,
			ImdbID:           "tt0133093",
			OriginalLanguage: "en",
			OriginalTitle:    "The Matrix\u200f",
			Overview:         "Awesome plot",
			Status:           "Released",
			Tagline:          "Welcome to the Real World.",
			Title:            "\u200eThe Matrix",
			Video:            false,
			VoteAverage:      7.599999904632568,
			VoteCount:        0x1086,
			Runtime:          0x88,
			ReleaseDate:      "1999-03-30",
			BackdropPath:     "/7u3pxc0K1wx32IleAkLv78MKgrw.jpg",
			Popularity:       3.1354422569274902,
			PosterPath:       "/ZPMhHXEhYB33YoTZZNNmezth0V.jpg",
			Genres: []struct {
				ID   int
				Name string
			}{
				{
					ID:   1,
					Name: "Action",
				},
				{
					ID:   2,
					Name: "Sci-Fi",
				},
			},
		}, nil
	}

	err := tm.GetDetails(context.Background(), m)
	if err != nil {
		log.Fatalf("Expected no error, got %q", err)
	}

	expected := &polochon.Movie{
		ImdbID:        "tt0133093",
		OriginalTitle: "The Matrix",
		Plot:          "Awesome plot",
		Rating:        7.6,
		Runtime:       136,
		SortTitle:     "The Matrix",
		Tagline:       "Welcome to the Real World.",
		ThumbURL:      "https://image.tmdb.org/t/p/original/ZPMhHXEhYB33YoTZZNNmezth0V.jpg",
		FanartURL:     "https://image.tmdb.org/t/p/original/7u3pxc0K1wx32IleAkLv78MKgrw.jpg",
		Title:         "The Matrix",
		TmdbID:        603,
		Votes:         4230,
		Year:          1999,
		Genres:        []string{"Action", "Sci-Fi"},
	}

	if !reflect.DeepEqual(m, expected) {
		t.Errorf("Failed to get movie details\nGot: %+v\nExpected: %+v", m, expected)
	}
}
