package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/Anicet78/SolanumStreaming/movies/internal/domain"
	"github.com/Anicet78/SolanumStreaming/movies/internal/jackett"
	"github.com/Anicet78/SolanumStreaming/movies/internal/store"
	"github.com/Anicet78/SolanumStreaming/movies/internal/tmdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type MovieService struct {
	store *store.Queries
}

func NewMovieService(store *store.Queries) *MovieService {
	return &MovieService{store: store}
}

func (s *MovieService) Search(ctx context.Context, params domain.SearchRequestQuery, lang string) (tmdb.SearchResponse, error) {
	var result tmdb.SearchResponse
	res, err := tmdb.New().
		SetQueryParam("language", lang).
		SetQueryParam("query", params.Title).
		SetQueryParam("include_adult", "false").
		SetQueryParam("page", strconv.Itoa(params.Page)).
		SetResult(&result).
		Get("/search/movie")
	if err != nil {
		return tmdb.SearchResponse{}, err
	} else if res.IsSuccess() == false {
		return tmdb.SearchResponse{}, domain.ErrTMDBRequestFailed
	}

	result.Results = slices.DeleteFunc(result.Results, func(m tmdb.Movie) bool {
		return m.PosterPath == ""
	})

	return result, nil
}

func (s *MovieService) GetNowPlaying(ctx context.Context, lang string) (tmdb.SearchResponse, error) {
	var nowPlaying tmdb.SearchResponse
	res, err := tmdb.New().
		SetQueryParam("language", lang).
		SetResult(&nowPlaying).
		Get("/movie/now_playing")
	if err != nil {
		return tmdb.SearchResponse{}, err
	} else if res.IsSuccess() == false {
		return tmdb.SearchResponse{}, domain.ErrTMDBRequestFailed
	}

	nowPlaying.Results = slices.DeleteFunc(nowPlaying.Results, func(m tmdb.Movie) bool {
		return m.PosterPath == ""
	})

	return nowPlaying, nil
}

func (s *MovieService) GetPopular(ctx context.Context, lang string) (tmdb.SearchResponse, error) {
	var popular tmdb.SearchResponse
	res, err := tmdb.New().
		SetQueryParam("language", lang).
		SetResult(&popular).
		Get("/movie/popular")
	if err != nil {
		return tmdb.SearchResponse{}, err
	} else if res.IsSuccess() == false {
		return tmdb.SearchResponse{}, domain.ErrTMDBRequestFailed
	}

	popular.Results = slices.DeleteFunc(popular.Results, func(m tmdb.Movie) bool {
		return m.PosterPath == ""
	})

	return popular, nil
}

func (s *MovieService) GetMovieInfos(ctx context.Context, userId pgtype.UUID, movieId int, lang string) (tmdb.Movie, error) {
	var result tmdb.Movie
	res, err := tmdb.New().
		SetQueryParam("language", lang).
		SetResult(&result).
		Get("/movie/" + strconv.Itoa(movieId))
	if err != nil {
		return tmdb.Movie{}, err
	} else if res.IsSuccess() == false {
		fmt.Printf("TMDB failed: status=%d url=%s body=%s",
			res.StatusCode(), res.Request.URL, res.String())
		return tmdb.Movie{}, domain.ErrTMDBRequestFailed
	}

	return result, nil
}

func (s *MovieService) SearchTorrent(ctx context.Context, userId pgtype.UUID, movieId int, clientCaps string) (domain.CollectionMovie, error) {
	movie, err := s.store.GetMovieInCollection(ctx, store.GetMovieInCollectionParams{
		UserID:  userId,
		MovieID: int32(movieId),
	})
	if err != nil {
		return domain.CollectionMovie{}, domain.ErrMovieNotInCollection
	}

	var TMDBResult tmdb.Movie
	res, err := tmdb.New().
		SetResult(&TMDBResult).
		SetPathParam("movie_id", strconv.Itoa(movieId)).
		Get("/movie/{movie_id}")
	if err != nil {
		return domain.CollectionMovie{}, err
	} else if res.IsSuccess() == false {
		return domain.CollectionMovie{}, domain.ErrTMDBRequestFailed
	}

	var torznabResponse jackett.TorznabResponse
	res, err = jackett.New().
		SetHeader("Accept", "application/rss+xml, application/xml").
		SetQueryParam("apikey", "apikey").
		SetQueryParam("t", "movie").
		SetQueryParam("q", TMDBResult.Title).
		SetQueryParam("year", TMDBResult.ReleaseDate[0:4]).
		SetResult(&torznabResponse).
		Get("/indexers/all/results/torznab")
	if err != nil {
		return domain.CollectionMovie{}, err
	} else if res.IsSuccess() == false {
		return domain.CollectionMovie{}, domain.ErrJackettRequestFailed
	}

	jackett.PrintResponse(torznabResponse)

	profile, err := jackett.ParseClientProfile(clientCaps)
	if err != nil {
		profile = nil
	}

	bestResult, err := jackett.FindBestResult(&torznabResponse, TMDBResult, profile, false)
	if err != nil {
		res, err = jackett.New().
			SetHeader("Accept", "application/rss+xml, application/xml").
			SetQueryParam("apikey", "apikey").
			SetQueryParam("t", "movie").
			SetQueryParam("imdbid", TMDBResult.IMDbID).
			SetQueryParam("year", TMDBResult.ReleaseDate[0:4]).
			SetResult(&torznabResponse).
			Get("/indexers/all/results/torznab")
		if err != nil {
			return domain.CollectionMovie{}, err
		} else if res.IsSuccess() == false {
			return domain.CollectionMovie{}, domain.ErrJackettRequestFailed
		}
		jackett.PrintResponse(torznabResponse)
		bestResult, err = jackett.FindBestResult(&torznabResponse, TMDBResult, profile, true)
		if err != nil {
			return domain.CollectionMovie{}, err
		}
	}

	jackett.PrintResult(bestResult.Torrent, 0)

	var link string
	if bestResult.Torrent.MagnetUri != "" {
		link = bestResult.Torrent.MagnetUri
	} else {
		link = bestResult.Torrent.Link
	}

	fmt.Printf("Movie Name: %s | MovieId: %d  |  TorrentLink: %s  |  Length: %d\n", TMDBResult.Title, movieId, link, TMDBResult.Runtime)

	movie, err = s.store.UpdateTorrent(ctx, store.UpdateTorrentParams{
		UserID:      userId,
		MovieID:     int32(movieId),
		TorrentLink: link,
	})
	if err != nil {
		return domain.CollectionMovie{}, err
	}

	return domain.CollectionMovie{
		MovieID:     int(movie.MovieID),
		TorrentLink: link,
		Length:      int(movie.Length),
		Progression: movie.Progression.Microseconds / 1000,
		AddedOn:     movie.AddedOn.Time,
		LastWatched: movie.LastWatched.Time,
	}, err
}

func (s *MovieService) GetCollection(ctx context.Context, userId pgtype.UUID) ([]domain.CollectionMovie, error) {
	movies, err := s.store.GetAllMoviesInCollection(ctx, userId)
	if err != nil {
		return nil, err
	}

	res := make([]domain.CollectionMovie, 0, len(movies))

	for _, u := range movies {
		res = append(res, domain.CollectionMovie{
			MovieID:     int(u.MovieID),
			TorrentLink: u.TorrentLink,
			Length:      int(u.Length),
			Progression: u.Progression.Microseconds / 1000,
			AddedOn:     u.AddedOn.Time,
			LastWatched: u.LastWatched.Time,
		})
	}

	return res, nil
}

func (s *MovieService) GetInCollection(ctx context.Context, userId pgtype.UUID, movieId int) (domain.CollectionMovie, error) {
	movie, err := s.store.GetMovieInCollection(ctx, store.GetMovieInCollectionParams{
		UserID:  userId,
		MovieID: int32(movieId),
	})
	if err != nil {
		return domain.CollectionMovie{}, domain.ErrMovieNotInCollection
	}

	return domain.CollectionMovie{
		MovieID:     int(movie.MovieID),
		TorrentLink: movie.TorrentLink,
		Length:      int(movie.Length),
		Progression: movie.Progression.Microseconds / 1000,
		AddedOn:     movie.AddedOn.Time,
		LastWatched: movie.LastWatched.Time,
	}, nil
}

func (s *MovieService) AddToCollection(ctx context.Context, userId pgtype.UUID, movieId int) (domain.CollectionMovie, error) {
	exists, err := s.store.GetMovieInCollection(ctx, store.GetMovieInCollectionParams{
		UserID:  userId,
		MovieID: int32(movieId),
	})
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return domain.CollectionMovie{}, err
		}
	} else if exists.UserID.Valid {
		return domain.CollectionMovie{}, domain.ErrMovieAlreadyInCollection
	}

	var TMDBResult tmdb.Movie
	res, err := tmdb.New().
		SetResult(&TMDBResult).
		SetPathParam("movie_id", strconv.Itoa(movieId)).
		Get("/movie/{movie_id}")
	if err != nil {
		return domain.CollectionMovie{}, err
	} else if res.IsSuccess() == false {
		return domain.CollectionMovie{}, domain.ErrTMDBRequestFailed
	}

	movie, err := s.store.UserAddMovieToCollection(ctx, store.UserAddMovieToCollectionParams{
		UserID:      userId,
		MovieID:     int32(movieId),
		TorrentLink: "",
		Length:      int32(TMDBResult.Runtime),
	})
	if err != nil {
		return domain.CollectionMovie{}, err
	}

	return domain.CollectionMovie{
		MovieID:     int(movie.MovieID),
		TorrentLink: movie.TorrentLink,
		Length:      int(movie.Length),
		Progression: movie.Progression.Microseconds / 1000,
		AddedOn:     movie.AddedOn.Time,
		LastWatched: movie.LastWatched.Time,
	}, err
}

func (s *MovieService) RemoveFromCollection(ctx context.Context, userId pgtype.UUID, movieId int) error {
	_, err := s.store.GetMovieInCollection(ctx, store.GetMovieInCollectionParams{
		UserID:  userId,
		MovieID: int32(movieId),
	})
	if err != nil {
		return domain.ErrMovieNotInCollection
	}

	_, err = s.store.DeleteMovieFromCollection(ctx, store.DeleteMovieFromCollectionParams{
		UserID:  userId,
		MovieID: int32(movieId),
	})

	return err
}
