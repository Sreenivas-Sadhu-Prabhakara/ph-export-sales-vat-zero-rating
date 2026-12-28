package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/ph-export-sales-vat-zero-rating/internal/zerorate"
)

// maxBodyBytes caps every request body. The interface never sends anything large.
const maxBodyBytes = 1 << 20

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin and nothing is sent anywhere else.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	today func() time.Time
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), today: zerorate.Today}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/claim", s.handleClaim)
	s.mux.HandleFunc("GET /api/packet", s.handlePacket)
	s.mux.HandleFunc("GET /api/packet.csv", s.handlePacketCSV)

	s.mux.HandleFunc("PUT /api/sale", s.handlePutSale)
	s.mux.HandleFunc("DELETE /api/sale", s.handleDeleteSale)
	s.mux.HandleFunc("PUT /api/purchase", s.handlePutPurchase)
	s.mux.HandleFunc("DELETE /api/purchase", s.handleDeletePurchase)
	s.mux.HandleFunc("PUT /api/quarter", s.handlePutQuarter)
	s.mux.HandleFunc("PUT /api/claimant", s.handlePutClaimant)
	s.mux.HandleFunc("PUT /api/param", s.handlePutParam)
	s.mux.HandleFunc("POST /api/param/confirm", s.handleConfirmParam)
}

// ---------- reads ----------

type paramView struct {
	zerorate.Param
	Value     string `json:"value"`
	Confirmed bool   `json:"confirmed"`
}

type option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type stateResponse struct {
	Today        string                       `json:"today"`
	DataFile     string                       `json:"dataFile"`
	Claimant     zerorate.Claimant            `json:"claimant"`
	Params       []paramView                  `json:"params"`
	Sales        []zerorate.Sale              `json:"sales"`
	Findings     map[string]*zerorate.Finding `json:"findings"`
	Purchases    []zerorate.Purchase          `json:"purchases"`
	Quarters     []zerorate.Quarter           `json:"quarters"`
	Attributions []option                     `json:"attributions"`
	Sizes        []option                     `json:"sizes"`
}

func sortedOptions(m map[string]string) []option {
	out := []option{}
	for k, v := range m {
		out = append(out, option{Value: k, Label: v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Value < out[j].Value })
	return out
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:        s.today().Format(zerorate.ISO),
		DataFile:     s.store.Path(),
		Attributions: sortedOptions(zerorate.Attributions),
		Sizes:        sortedOptions(zerorate.TaxpayerSizes),
	}
	s.store.Read(func(reg *zerorate.Register) {
		out.Claimant = reg.Claimant
		for _, p := range zerorate.Params {
			out.Params = append(out.Params, paramView{Param: p, Value: reg.Settings.Value(p.Key), Confirmed: reg.Settings.IsConfirmed(p.Key)})
		}
		out.Sales = append([]zerorate.Sale{}, reg.Sales...)
		out.Findings = zerorate.CheckAll(reg.Sales)
		out.Purchases = append([]zerorate.Purchase{}, reg.Purchases...)
		out.Quarters = append([]zerorate.Quarter{}, reg.Quarters...)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) claim(r *http.Request) (zerorate.Claim, zerorate.Packet, error) {
	end := strings.TrimSpace(r.URL.Query().Get("end"))
	var c zerorate.Claim
	var p zerorate.Packet
	var err error
	today := s.today()
	s.store.Read(func(reg *zerorate.Register) {
		c, err = zerorate.ComputeClaim(reg, end, today)
		if err == nil {
			p = zerorate.BuildPacket(reg, c)
		}
	})
	return c, p, err
}

func (s *Server) handleClaim(w http.ResponseWriter, r *http.Request) {
	c, _, err := s.claim(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handlePacket(w http.ResponseWriter, r *http.Request) {
	_, p, err := s.claim(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handlePacketCSV(w http.ResponseWriter, r *http.Request) {
	c, p, err := s.claim(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	section := r.URL.Query().Get("section")
	var buf strings.Builder
	if err := zerorate.WriteCSV(&buf, p, section); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// The file name carries the quarter and the section only, never a name or TIN.
	name := fmt.Sprintf("vat-refund-%s-%s.csv", c.QuarterEnd, section)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = io.WriteString(w, buf.String())
}

// ---------- writes ----------

func (s *Server) handlePutSale(w http.ResponseWriter, r *http.Request) {
	var in zerorate.SaleInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	now := time.Now()
	sale, err := zerorate.BuildSale(in, s.today())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var id string
	if err := s.store.Write(func(reg *zerorate.Register) error {
		var err error
		id, err = reg.PutSale(sale, now)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

func (s *Server) handleDeleteSale(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if err := s.store.Write(func(reg *zerorate.Register) error { return reg.DeleteSale(id) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"deleted": id})
}

func (s *Server) handlePutPurchase(w http.ResponseWriter, r *http.Request) {
	var in zerorate.PurchaseInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	p, err := zerorate.BuildPurchase(in, s.today())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var id string
	if err := s.store.Write(func(reg *zerorate.Register) error {
		var err error
		id, err = reg.PutPurchase(p, time.Now())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

func (s *Server) handleDeletePurchase(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if err := s.store.Write(func(reg *zerorate.Register) error { return reg.DeletePurchase(id) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"deleted": id})
}

func (s *Server) handlePutQuarter(w http.ResponseWriter, r *http.Request) {
	var in zerorate.QuarterInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	q, err := zerorate.BuildQuarter(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *zerorate.Register) error { reg.PutQuarter(q); return nil }); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, q)
}

func (s *Server) handlePutClaimant(w http.ResponseWriter, r *http.Request) {
	var in zerorate.Claimant
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, ok := zerorate.TaxpayerSizes[in.Size]; !ok {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a taxpayer size", in.Size))
		return
	}
	in.Name, in.TIN, in.RDO, in.Address = strings.TrimSpace(in.Name), strings.TrimSpace(in.TIN), strings.TrimSpace(in.RDO), strings.TrimSpace(in.Address)
	if err := s.store.Write(func(reg *zerorate.Register) error { reg.Claimant = in; return nil }); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

type paramRequest struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func (s *Server) handlePutParam(w http.ResponseWriter, r *http.Request) {
	var in paramRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	in.Value = strings.TrimSpace(in.Value)
	if err := zerorate.ValidateParam(in.Key, in.Value); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *zerorate.Register) error {
		reg.Settings.Values[in.Key] = in.Value
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

func (s *Server) handleConfirmParam(w http.ResponseWriter, r *http.Request) {
	var in paramRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	known := false
	for _, p := range zerorate.Params {
		known = known || p.Key == in.Key
	}
	if !known {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a figure this tool uses", in.Key))
		return
	}
	if err := s.store.Write(func(reg *zerorate.Register) error {
		// The value confirmed is the one the operator saw on screen; if the
		// figure changed in between, the confirmation is refused.
		if current := reg.Settings.Value(in.Key); current != strings.TrimSpace(in.Value) {
			return fmt.Errorf("the figure is now %q, not %q: reload and check it again", current, in.Value)
		}
		reg.Settings.Confirmed[in.Key] = reg.Settings.Value(in.Key)
		return nil
	}); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

// ---------- helpers ----------

func decodeBody(r *http.Request, target any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("the request had no body")
		}
		return fmt.Errorf("the request could not be read: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
