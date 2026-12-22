package db

import (
	"database/sql"
	"fmt"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

type storedAlbum struct {
	domain.Album
	title       string
	fromCatalog bool
}

func splitAlbums(tx *sql.Tx) error {
	albums, err := albumsWithSongs(tx)
	if err != nil {
		return fmt.Errorf("read the albums: %w", err)
	}
	for _, album := range albums {
		for _, songs := range album.Misfiled(album.title, album.fromCatalog) {
			if err := moveToOwnAlbum(tx, album.ID, songs); err != nil {
				return fmt.Errorf("split album %s: %w", album.ID, err)
			}
		}
	}
	return nil
}

func albumsWithSongs(tx *sql.Tx) ([]storedAlbum, error) {
	rows, err := tx.Query(`SELECT a.id, a.title, COALESCE(aa.title, ''),
		json_type(a.metadata, '$.tracks') IS NOT NULL OR COALESCE(json_extract(a.metadata, '$.provider'), '') != '',
		e.id, COALESCE(ea.title, ''),
		COALESCE(json_extract(f.metadata, '$.tags.album_artist'), ''), COALESCE(json_extract(f.metadata, '$.tags.artist'), ''),
		COALESCE(json_extract(f.metadata, '$.tags.album'), ''), COALESCE(json_extract(f.metadata, '$.tags.compilation'), '') = '1',
		COALESCE(json_extract(e.properties, '$.disc_number'), 0), COALESCE(json_extract(e.properties, '$.track_number'), 0),
		e.deleted_at IS NOT NULL
		FROM entities e
		CROSS JOIN entities a ON a.id = json_extract(e.properties, '$.album') AND a.type = 'album'
		LEFT JOIN entities aa ON aa.id = json_extract(a.properties, '$.artist')
		LEFT JOIN entities ea ON ea.id = json_extract(e.properties, '$.artist')
		LEFT JOIN entities f ON f.id = json_extract(e.properties, '$.file')
		WHERE e.type = 'track' AND NOT EXISTS (SELECT 1 FROM activity x WHERE x.entity_id = a.id AND x.action = 'updated')
		ORDER BY a.id, e.created_at, e.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var albums []storedAlbum
	for rows.Next() {
		var a storedAlbum
		var s domain.Song
		if err := rows.Scan(&a.ID, &a.title, &a.Artist, &a.fromCatalog, &s.ID, &s.Artist,
			&s.AlbumArtist, &s.TagArtist, &s.TagAlbum, &s.Compilation, &s.Disc, &s.Number, &s.Trashed); err != nil {
			return nil, err
		}
		if len(albums) == 0 || albums[len(albums)-1].ID != a.ID {
			albums = append(albums, a)
		}
		albums[len(albums)-1].Songs = append(albums[len(albums)-1].Songs, s)
	}
	return albums, rows.Err()
}

func moveToOwnAlbum(tx *sql.Tx, from domain.Ref, songs []domain.Song) error {
	to := domain.NewID()
	if _, err := tx.Exec(`INSERT INTO entities (id, type, title, properties, locked, created_at, updated_at, deleted_at)
		SELECT ?, a.type, a.title, json_object('artist', json_extract(e.properties, '$.artist')), a.locked, e.created_at, e.created_at, a.deleted_at
		FROM entities a, entities e WHERE a.id = ? AND e.id = ?`, to, from, songs[0].ID); err != nil {
		return err
	}
	for _, song := range songs {
		if _, err := tx.Exec(`UPDATE entities SET properties = json_set(properties, '$.album', ?) WHERE id = ?`, to.String(), song.ID); err != nil {
			return err
		}
	}
	return nil
}
