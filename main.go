package main

import (
	cryptorand "crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/gosimple/slug"
)

type Players map[string]map[string]string
type Player struct {
	Slug   string
	Name   string
	Token  string
	Friend string
}

const (
	playersFile  = "players/players.txt"
	friendsFile  = "data/friends.json"
	templateFile = "templates/template.html"
	indexFile    = "templates/index.html"
)

func main() {

	// Command-line arguments for the initial generation of player-friend pairs
	// Usage: go run main.go shuffle
	if len(os.Args) >= 2 {
		command := os.Args[1]
		if command == "shuffle" {
			shufflePlayers()
			os.Exit(0)
		}
		if command == "show" {
			players, err := getPlayers()
			if err != nil {
				log.Fatalln(err)
			}
			fmt.Println(players)
			os.Exit(0)
		}
		log.Fatalln("Please specify a command: shuffle or show")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", homeHandler)
	mux.HandleFunc("POST /{$}", createPlayersHandler)
	mux.HandleFunc("POST /links", currentLinksHandler)
	mux.HandleFunc("GET /{player}", playerHandler)

	err := http.ListenAndServe(":3000", mux)
	if err != nil {
		log.Fatalln("Error starting server:", err)
	}
}

// playerHandler handles GET requests to /{player}.
// It displays the player's secret friend.
func playerHandler(w http.ResponseWriter, req *http.Request) {
	slug := req.PathValue("player")

	players, err := getPlayers()
	if err != nil {
		http.Error(w, "Secret Santa list has not been created", http.StatusNotFound)
		return
	}
	player := parsePlayer(players, slug)
	if player.Name == "" {
		http.NotFound(w, req)
		return
	}
	query := req.URL.Query()
	token := query.Get("token")
	if token != player.Token {
		log.Println("Wrong token")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	tmpl, err := template.ParseFiles(templateFile)
	if err != nil {
		http.Error(w, "Could not load player page", http.StatusInternalServerError)
		return
	}
	if err := tmpl.Execute(w, player); err != nil {
		log.Println("Rendering player page:", err)
	}
}

func parsePlayer(players Players, slug string) Player {
	playerdict, ok := players[slug]
	if !ok {
		return Player{}
	}

	return Player{
		Slug:   slug,
		Name:   playerdict["name"],
		Token:  playerdict["token"],
		Friend: playerdict["friend"],
	}
}

func getPlayers() (Players, error) {
	contents, err := os.ReadFile(friendsFile)
	if err != nil {
		return nil, err
	}

	dict := Players{}
	if err := json.Unmarshal(contents, &dict); err != nil {
		return nil, err
	}
	return dict, nil
}

func randomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := cryptorand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func createAssignments(players []string) (Players, error) {
	shuffledIndexes := rand.Perm(len(players))
	dict := Players{}

	// We generated a shuffled list of indexes, so we loop
	// around it setting the giver-taker pairs.
	for i := 0; i < len(players); i++ {
		j := (i + 1) % len(players)
		giver := players[shuffledIndexes[i]]
		receiver := players[shuffledIndexes[j]]

		playerSlug := slug.Make(giver)
		dict[playerSlug] = map[string]string{}
		dict[playerSlug]["slug"] = playerSlug
		dict[playerSlug]["name"] = giver
		token, err := randomString(16)
		if err != nil {
			return nil, err
		}
		dict[playerSlug]["token"] = token
		dict[playerSlug]["friend"] = receiver
	}
	return dict, nil
}

func savePlayers(players Players) error {
	contents, err := json.Marshal(players)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(friendsFile), 0750); err != nil {
		return err
	}
	return os.WriteFile(friendsFile, contents, 0600)
}

type Link struct {
	Name string
	URL  string
}

type PageData struct {
	Players string
	Error   string
	Links   []Link
}

func homeHandler(w http.ResponseWriter, r *http.Request) {
	renderHome(w, PageData{})
}

func createPlayersHandler(w http.ResponseWriter, r *http.Request) {
	if !authorizeForm(w, r) {
		return
	}

	playerText := r.FormValue("players")
	players, err := parsePlayerNames(playerText)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		renderHome(w, PageData{Players: playerText, Error: err.Error()})
		return
	}

	assignments, err := createAssignments(players)
	if err != nil {
		log.Println("Generating player tokens:", err)
		http.Error(w, "Could not create player links. Please try again.", http.StatusInternalServerError)
		return
	}
	if err := savePlayers(assignments); err != nil {
		log.Println("Saving player assignments:", err)
		http.Error(w, "Could not save the player list. Please try again.", http.StatusInternalServerError)
		return
	}

	links := makeLinks(assignments, players, requestBaseURL(r))
	renderHome(w, PageData{Players: playerText, Links: links})
}

func currentLinksHandler(w http.ResponseWriter, r *http.Request) {
	if !authorizeForm(w, r) {
		return
	}

	assignments, err := getPlayers()
	if err != nil || len(assignments) == 0 {
		renderHome(w, PageData{Error: "There is no current player list to show."})
		return
	}

	names := make([]string, 0, len(assignments))
	for _, player := range assignments {
		names = append(names, player["name"])
	}
	sort.Strings(names)
	links := makeLinks(assignments, names, requestBaseURL(r))
	renderHome(w, PageData{Links: links})
}

func authorizeForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		renderHome(w, PageData{Error: "Please submit a form smaller than 64 KB."})
		return false
	}
	creationKey := os.Getenv("SECRET_SANTA_KEY")
	if creationKey == "" {
		http.Error(w, "List management is disabled because SECRET_SANTA_KEY is not configured.", http.StatusServiceUnavailable)
		return false
	}
	if !validCreationKey(creationKey, r.FormValue("key")) {
		w.WriteHeader(http.StatusForbidden)
		renderHome(w, PageData{Error: "The creation key is incorrect. Please try again."})
		return false
	}
	return true
}

func requestBaseURL(r *http.Request) string {
	baseURL := strings.TrimRight(os.Getenv("SECRET_SANTA_URL"), "/")
	if baseURL != "" {
		return baseURL
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func makeLinks(assignments Players, names []string, baseURL string) []Link {
	links := make([]Link, 0, len(names))
	for _, name := range names {
		playerSlug := slug.Make(name)
		entry := assignments[playerSlug]
		links = append(links, Link{
			Name: name,
			URL:  fmt.Sprintf("%s/%s?token=%s", baseURL, playerSlug, entry["token"]),
		})
	}
	return links
}

func validCreationKey(configuredKey, providedKey string) bool {
	return configuredKey != "" && subtle.ConstantTimeCompare([]byte(configuredKey), []byte(providedKey)) == 1
}

func parsePlayerNames(text string) ([]string, error) {
	lines := strings.Split(text, "\n")
	players := make([]string, 0, len(lines))
	seenNames := make(map[string]bool)
	seenSlugs := make(map[string]bool)
	for _, line := range lines {
		name := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if name == "" {
			continue
		}
		if strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return nil, fmt.Errorf("Player names cannot contain control characters.")
		}
		if seenNames[strings.ToLower(name)] {
			return nil, fmt.Errorf("Each player must have a unique name: %q appears more than once.", name)
		}
		playerSlug := slug.Make(name)
		if playerSlug == "" || seenSlugs[playerSlug] {
			return nil, fmt.Errorf("Player names must produce unique links. Check the name %q.", name)
		}
		seenNames[strings.ToLower(name)] = true
		seenSlugs[playerSlug] = true
		players = append(players, name)
	}
	if len(players) < 2 {
		return nil, fmt.Errorf("Enter at least two player names, one per line.")
	}
	return players, nil
}

func renderHome(w http.ResponseWriter, data PageData) {
	tmpl, err := template.ParseFiles(indexFile)
	if err != nil {
		http.Error(w, "Could not load setup page", http.StatusInternalServerError)
		return
	}
	if err := tmpl.Execute(w, data); err != nil {
		log.Println("Rendering setup page:", err)
	}
}

func shufflePlayers() {
	contents, err := os.ReadFile(playersFile)
	if err != nil {
		log.Fatalln(playersFile+" could not be read:", err)
	}
	players, err := parsePlayerNames(string(contents))
	if err != nil {
		log.Fatalln(err)
	}
	assignments, err := createAssignments(players)
	if err != nil {
		log.Fatalln("Could not generate player tokens:", err)
	}
	if err := savePlayers(assignments); err != nil {
		log.Fatalln("Could not save player assignments:", err)
	}
	fmt.Println("Storing player-friend pairs in " + friendsFile)
}
