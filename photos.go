package main

import (
	"bytes"
	"database/sql"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
)

type photo struct {
	data []byte
	mime string
}

func readPhoto(file *multipart.FileHeader) (photo, error) {
	invalid := errors.New("Use fotos JPEG ou PNG de até 12 MB e 25 megapixels cada.")
	if file.Size > 12<<20 {
		return photo{}, invalid
	}
	f, err := file.Open()
	if err != nil {
		return photo{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return photo{}, err
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || config.Width*config.Height > 25000000 {
		return photo{}, invalid
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return photo{}, invalid
	}
	return photo{data, "image/" + format}, nil
}

func (a *app) photos(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		var p photo
		err := a.db.QueryRow("SELECT foto,mime FROM agenda WHERE id=? AND foto IS NOT NULL", r.URL.Query().Get("id")).Scan(&p.data, &p.mime)
		if err == sql.ErrNoRows {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", p.mime)
		w.Header().Set("Content-Disposition", "inline")
		w.Write(p.data)
		return
	}
	day, err := strconv.Atoi(r.URL.Query().Get("dia"))
	if err != nil || day < 1 {
		http.NotFound(w, r)
		return
	}
	back := "/dias?abrir=" + strconv.Itoa(day)
	reject := func() { http.Redirect(w, r, back+"&erro=fotos", 303) }
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	if err = r.ParseMultipartForm(4 << 20); err != nil {
		reject()
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["fotos"]
	if len(files) == 0 || len(files) > 8 {
		reject()
		return
	}
	var photos []photo
	for _, file := range files {
		p, err := readPhoto(file)
		if err != nil {
			reject()
			return
		}
		photos = append(photos, p)
	}
	tx, err := a.db.Begin()
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	var enrollment int
	err = tx.QueryRow("SELECT matricula FROM dias WHERE id=?", day).Scan(&enrollment)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	for _, p := range photos {
		_, err = tx.Exec(`INSERT INTO agenda(dia_id,matricula,tipo,titulo,detalhes,data,hora,estado,foto,mime)
 VALUES(?,?,'Foto da agenda','Foto do caderno','','','','Ciente',?,?)`, day, enrollment, p.data, p.mime)
		if err != nil {
			fail(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		fail(w, err)
		return
	}
	http.Redirect(w, r, back, 303)
}
