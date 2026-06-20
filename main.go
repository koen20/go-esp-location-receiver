package main

import (
	"encoding/binary"
	"encoding/xml"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type GPSPoint struct {
	Latitude  float64
	Longitude float64
	Altitude  float32
	Speed     float32
	Timestamp uint64
}

type GPX struct {
	XMLName xml.Name `xml:"gpx"`
	Version string   `xml:"version,attr"`
	Creator string   `xml:"creator,attr"`
	Xmlns   string   `xml:"xmlns,attr"`
	Trk     Trk      `xml:"trk"`
}

type Trk struct {
	Name   string `xml:"name"`
	TrkSeg TrkSeg `xml:"trkseg"`
}

type TrkSeg struct {
	TrkPt []TrkPt `xml:"trkpt"`
}

type TrkPt struct {
	Lat  float64 `xml:"lat,attr"`
	Lon  float64 `xml:"lon,attr"`
	Ele  float32 `xml:"ele,omitempty"`
	Time string  `xml:"time,omitempty"`
}

const (
	outputDir = "./tracks"
	port      = ":3000"
)

func main() {
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		log.Fatalf("Failed to create output directory: %v", err)
	}

	http.HandleFunc("/", handleUpload)

	log.Printf("Starting server on port %s...", port)
	if err := http.ListenAndServe(port, nil); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}

func handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Always ensure the request body is fully drained before returning.
	// This prevents TCP socket issues on the ESP32 side if we exit early.
	defer func() {
		io.Copy(io.Discard, r.Body)
		r.Body.Close()
	}()

	var points []GPSPoint
	var parseErr error

	for {
		var pt GPSPoint
		err := binary.Read(r.Body, binary.LittleEndian, &pt)
		if err == io.EOF {
			break
		}
		if err != nil {
			parseErr = err
			break
		}
		points = append(points, pt)
	}

	// If the file is completely empty, return 200 OK so the ESP32 can delete it.
	if len(points) == 0 {
		log.Printf("Received empty or zero-point file. Returning 200 OK to allow deletion.")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Empty file accepted."))
		return
	}

	if parseErr != nil {
		log.Printf("Warning: Error parsing binary data mid-stream: %v", parseErr)
		// We still process the partial points we received rather than discarding the whole track.
	}

	// Determine the track's date and time.
	// We use the timestamp of the first GPS point if available; otherwise, we fall back to the server's current time.
	var trackTime time.Time
	if points[0].Timestamp > 0 {
		trackTime = time.UnixMilli(int64(points[0].Timestamp)).UTC()
	} else {
		trackTime = time.Now().UTC()
	}

	// Format: YYYY-MM-DD_HH-MM-SS (e.g., 2023-10-27_14-30-05)
	baseName := trackTime.Format("2006-01-02_15-04-05")
	gpxFileName := baseName + ".gpx"
	gpxFilePath := filepath.Join(outputDir, gpxFileName)

	log.Printf("Parsed %d GPS points. Target file: %s", len(points), gpxFileName)

	// Save GPX
	gpxData := convertToGPX(baseName, points)

	file, err := os.Create(gpxFilePath)
	if err != nil {
		log.Printf("Failed to create file: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	if _, err := file.Write([]byte(xml.Header)); err != nil {
		log.Printf("Failed to write XML header: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	encoder := xml.NewEncoder(file)
	encoder.Indent("", "  ")
	if err := encoder.Encode(gpxData); err != nil {
		log.Printf("Failed to encode GPX XML: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	log.Printf("Saved GPX file to %s", gpxFilePath)
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("Upload processed successfully."))
}

func convertToGPX(name string, points []GPSPoint) GPX {
	gpxPts := make([]TrkPt, len(points))
	for i, pt := range points {
		t := time.UnixMilli(int64(pt.Timestamp)).UTC()
		timeStr := t.Format("2006-01-02T15:04:05.000Z")

		gpxPts[i] = TrkPt{
			Lat:  pt.Latitude,
			Lon:  pt.Longitude,
			Ele:  pt.Altitude,
			Time: timeStr,
		}
	}

	return GPX{
		Version: "1.1",
		Creator: "Go ESP32 Receiver Backend",
		Xmlns:   "http://www.topografix.com/GPX/1/1",
		Trk: Trk{
			Name: name,
			TrkSeg: TrkSeg{
				TrkPt: gpxPts,
			},
		},
	}
}
