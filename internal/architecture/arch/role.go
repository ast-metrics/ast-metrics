package arch

import (
	"fmt"
	"sort"
	"strings"
)

// The roles a component can hold in a view. They are read from where it
// sits among the others, never from its name.
const (
	Entry      = "Entry point"
	Foundation = "Foundation"
	Core       = "Core"
	Shared     = "Shared"
	Feature    = "Feature"
	Alone      = "On its own"
)

// Speak is something a component does with the outside world, told by the
// libraries its files import.
type Speak struct {
	What      string   `json:"what"`
	Files     int      `json:"files"`
	Libraries []string `json:"libraries"`
}

// Used is a place of a component the others import.
type Used struct {
	Path string `json:"path"`
	By   int    `json:"by"`
}

// Portrait is what can be said of a component of a view.
type Portrait struct {
	Role string `json:"role"`
	// Why is the fact the role is read from.
	Why    string  `json:"why"`
	Speaks []Speak `json:"speaks,omitempty"`
	// Doors are the places of the component most imported by the others.
	Doors []Used `json:"doors,omitempty"`
	// Rest counts the components that depend on it, directly or not, and
	// Reach those it depends on, the dependencies against the layers set
	// aside.
	Rest, Reach int
	// Surface counts the files of the component the others import.
	Surface int `json:"surface,omitempty"`
	// Touches is the share, in percent, of the rest of the code that
	// depends on the component, directly or not: what a change to it can
	// reach. It is told by a model that was studied, as is what follows.
	Touches int `json:"touches,omitempty"`
	// StandsOn is the share, in percent, of the rest of the code the
	// component depends on, directly or not, and StandsOnLines how many
	// lines that is.
	StandsOn      int `json:"standsOn,omitempty"`
	StandsOnLines int `json:"standsOnLines,omitempty"`
	// Commits and Authors count who changed the component over the period
	// studied; Lead made the most commits, LeadShare percent of them.
	Commits   int    `json:"commits,omitempty"`
	Authors   int    `json:"authors,omitempty"`
	Lead      string `json:"lead,omitempty"`
	LeadShare int    `json:"leadShare,omitempty"`
	// Assisted is the share of those commits, in percent, that name a
	// coding assistant as author or co-author. Commits that do not say so
	// are not counted: it is a floor.
	Assisted int `json:"assisted,omitempty"`
	// Written counts the lines the commits of the period wrote in the
	// component, Rewritten those removed or changed within two weeks.
	Written   int `json:"written,omitempty"`
	Rewritten int `json:"rewritten,omitempty"`
	// Copied is the share of the component's code, in percent, that exists
	// in more than one place, CopiedLines how many lines that is, and Twins
	// the components it shares copies with.
	Copied      int    `json:"copied,omitempty"`
	CopiedLines int    `json:"copiedLines,omitempty"`
	Twins       []Twin `json:"twins,omitempty"`
	// Together are the components that change in the same commits.
	Together []Together `json:"together,omitempty"`
}

// A habit is a family of libraries that tells what the code importing
// them does. A pattern is a prefix ending where a name does; "=" asks for
// the whole name and "~" for the pattern anywhere.
type habit struct {
	what     string
	patterns []string
}

var habits = []habit{
	{"calls an AI model", []string{"openai", "anthropic", "@anthropic-ai", "langchain", "@langchain", "prism\\prism", "ollama", "mistralai", "google.generativeai", "github.com/sashabaranov/go-openai", "github.com/anthropics",
		"org.springframework.ai", "microsoft.semantickernel", "~bedrock", "llama_index", "transformers", "async_openai"}},
	{"runs background jobs", []string{"illuminate\\queue", "illuminate\\bus", "illuminate\\contracts\\queue", "illuminate\\contracts\\bus", "illuminate\\foundation\\bus", "illuminate\\foundation\\queue",
		"symfony\\component\\messenger", "celery", "bullmq", "sidekiq", "hangfire", "quartz", "org.quartz", "org.springframework.scheduling", "github.com/robfig/cron", "apscheduler", "=rq", "@nestjs/schedule", "@nestjs/bull"}},
	{"calls other services", []string{"illuminate\\http\\client", "illuminate\\support\\facades\\http", "symfony\\component\\httpclient", "symfony\\contracts\\httpclient", "=requests", "httpx", "axios", "reqwest", "guzzlehttp", "system.net.http",
		"google.golang.org/grpc", "tonic", "io.grpc", "@nestjs/microservices"}},
	{"serves HTTP", []string{"net/http", "github.com/gin-gonic", "github.com/labstack/echo", "github.com/go-chi", "github.com/gorilla/mux", "github.com/gofiber", "github.com/julienschmidt/httprouter",
		"=express", "fastify", "=koa", "@nestjs/platform-express", "@nestjs/platform-fastify", "=http", "=https", "flask", "fastapi", "starlette", "aiohttp", "werkzeug", "django.http", "django.urls",
		"symfony\\component\\httpfoundation", "symfony\\component\\httpkernel", "symfony\\component\\routing", "illuminate\\http", "illuminate\\routing", "illuminate\\support\\facades\\route", "inertia", "psr\\http",
		"axum", "actix_web", "hyper", "warp", "rocket", "org.springframework.web", "org.springframework.http", "jakarta.ws.rs", "javax.ws.rs", "jakarta.servlet", "javax.servlet",
		"microsoft.aspnetcore.mvc", "microsoft.aspnetcore.http", "microsoft.aspnetcore.routing", "microsoft.aspnetcore.builder"}},
	{"stores data", []string{"database/sql", "gorm.io", "github.com/jackc/pgx", "github.com/jmoiron/sqlx", "go.mongodb.org", "~redis", "go.etcd.io/bbolt", "github.com/lib/pq", "github.com/go-sql-driver",
		"doctrine\\dbal", "doctrine\\orm", "=pdo", "illuminate\\database", "illuminate\\support\\facades\\db", "illuminate\\support\\facades\\schema", "illuminate\\support\\facades\\cache", "illuminate\\contracts\\cache", "sqlalchemy", "psycopg", "psycopg2", "sqlite3", "pymongo", "django.db",
		"typeorm", "@nestjs/typeorm", "@prisma", "mongoose", "sequelize", "knex", "=pg", "mysql", "mysql2", "diesel", "rusqlite", "sea_orm", "sqlx",
		"jakarta.persistence", "javax.persistence", "java.sql", "javax.sql", "org.hibernate", "org.springframework.data", "org.springframework.jdbc",
		"microsoft.entityframeworkcore", "dapper", "npgsql", "microsoft.data.sqlclient", "system.data"}},
	{"draws the interface", []string{"react", "react-dom", "vue", "svelte", "@angular", "solid-js", "=lit", "preact", "@mantine", "@patternfly", "@mui", "radix-ui", "@radix-ui", "@headlessui",
		"avalonia", "system.windows", "javax.swing", "javafx", "github.com/charmbracelet", "egui", "iced", "gtk", "ratatui", "crossterm", "twig", "jinja2"}},
	{"command-line tools", []string{"github.com/spf13/cobra", "github.com/spf13/pflag", "=flag", "github.com/urfave/cli", "github.com/alecthomas/kingpin", "github.com/alecthomas/kong",
		"clap", "structopt", "=argparse", "=click", "typer", "commander", "yargs", "symfony\\component\\console", "illuminate\\console", "picocli", "system.commandline"}},
	{"exchanges messages", []string{"~kafka", "~amqp", "~rabbitmq", "github.com/nats-io", "~mqtt", "masstransit", "azure.messaging", "~websocket", "socket.io", "=ws", "illuminate\\broadcasting", "illuminate\\contracts\\broadcasting", "pusher"}},
	{"runs on cloud services", []string{"github.com/aws", "aws", "~aws-sdk", "boto3", "botocore", "cloud.google.com", "google.cloud", "github.com/azure", "azure.storage", "azure.identity", "k8s.io", "~kubernetes",
		"github.com/docker", "github.com/moby", "=docker", "amazon", "software.amazon", "com.amazonaws", "github.com/hashicorp/consul", "github.com/hashicorp/vault"}},
	{"handles security", []string{"crypto", "golang.org/x/crypto", "~jwt", "~oauth", "bcrypt", "=hashlib", "=hmac", "cryptography", "passlib", "java.security", "javax.crypto", "system.security",
		"microsoft.aspnetcore.identity", "microsoft.aspnetcore.authorization", "microsoft.aspnetcore.authentication", "symfony\\component\\security", "illuminate\\auth", "illuminate\\contracts\\auth", "illuminate\\support\\facades\\auth", "cose", "webauthn", "=ring", "rustls", "openssl", "org.bouncycastle"}},
	{"reports metrics and errors", []string{"github.com/prometheus/client_golang", "go.opentelemetry.io", "~opentelemetry", "~sentry", "io.micrometer", "prometheus_client", "prom-client"}},
	{"parses code", []string{"go/ast", "go/parser", "go/token", "go/types", "~tree_sitter", "~tree-sitter", "phpparser", "=syn", "org.antlr", "microsoft.codeanalysis", "=ast", "=typescript", "@babel"}},
	{"takes payments", []string{"stripe", "github.com/stripe", "braintree", "~paypal"}},
	{"sends mail", []string{"net/smtp", "=smtplib", "nodemailer", "mailkit", "jakarta.mail", "javax.mail", "symfony\\component\\mailer", "illuminate\\mail", "illuminate\\support\\facades\\mail", "symfony\\component\\mime", "phpmailer", "lettre"}},
}

func boundary(c byte) bool {
	return !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9')
}

func (h habit) matches(library string) bool {
	for _, p := range h.patterns {
		switch {
		case p[0] == '=':
			if library == p[1:] {
				return true
			}
		case p[0] == '~':
			if strings.Contains(library, p[1:]) {
				return true
			}
		case strings.HasPrefix(library, p) && (len(library) == len(p) || boundary(library[len(p)])):
			return true
		}
	}
	return false
}

// Portraits describes every component of a view.
func (v *View) Portraits(l *Layers) []Portrait {
	n := len(v.Nodes)
	out, in := make([][]int, n), make([][]int, n)
	linked := make([]bool, n)
	against := make([]int, n)
	for i, e := range v.Edges {
		linked[e.From], linked[e.To] = true, true
		if l.Back[i] {
			against[e.From]++
		} else {
			out[e.From] = append(out[e.From], e.To)
			in[e.To] = append(in[e.To], e.From)
		}
	}
	reach := func(next [][]int, from int) int {
		seen := map[int]bool{from: true}
		stack := []int{from}
		for len(stack) > 0 {
			a := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, b := range next[a] {
				if !seen[b] {
					seen[b] = true
					stack = append(stack, b)
				}
			}
		}
		return len(seen) - 1
	}
	others := 0
	for i := range linked {
		if linked[i] {
			others++
		}
	}
	others--
	portraits := make([]Portrait, n)
	for i := range portraits {
		p := &portraits[i]
		p.Rest, p.Reach = reach(in, i), reach(out, i)
		switch {
		case !linked[i]:
			p.Role, p.Why = Alone, "It imports nothing here, and nothing here imports it."
		case p.Rest == 0:
			p.Role, p.Why = Entry, fmt.Sprintf("Nothing here depends on it. It rests on %s.", count(p.Reach, others))
		case p.Reach == 0:
			p.Role, p.Why = Foundation, fmt.Sprintf("%s on it. It depends on none of them.", rest(p.Rest, others))
		case 2*p.Rest >= others:
			p.Role, p.Why = Core, fmt.Sprintf("%s on it, and it rests on %s.", rest(p.Rest, others), count(p.Reach, others))
		case p.Rest > p.Reach:
			p.Role, p.Why = Shared, fmt.Sprintf("%s on it, and it rests on %s.", rest(p.Rest, others), count(p.Reach, others))
		default:
			p.Role, p.Why = Feature, fmt.Sprintf("It rests on %s; %s on it.", count(p.Reach, others), rest(p.Rest, others))
		}
	}
	for i := range portraits {
		// The role is read with the dependencies against the layers set
		// aside: say so where there are some.
		switch {
		case against[i] == 1:
			portraits[i].Why += " That is without 1 dependency of its own that runs against the layers."
		case against[i] > 1:
			portraits[i].Why += fmt.Sprintf(" That is without %d dependencies of its own that run against the layers.", against[i])
		}
	}
	v.speaks(portraits)
	v.doors(portraits)
	v.depth(portraits)
	v.copies(portraits)
	return portraits
}

func count(k, of int) string {
	if k == of && of > 1 {
		return "all the others"
	}
	return fmt.Sprintf("%d of the %d others", k, of)
}

func rest(k, of int) string {
	switch {
	case k == of && of > 1:
		return "All the others rest"
	case k == 1:
		return fmt.Sprintf("1 of the %d others rests", of)
	}
	return fmt.Sprintf("%d of the %d others rest", k, of)
}

func (v *View) speaks(portraits []Portrait) {
	m := v.model
	if m == nil {
		return
	}
	type tally struct {
		files     int
		libraries map[string]int
	}
	tallies := make([]map[int]*tally, len(v.Nodes))
	for i, libraries := range m.Libs {
		o := v.owner[i]
		if o < 0 || len(libraries) == 0 {
			continue
		}
		hit := map[int]bool{}
		for _, library := range libraries {
			lower := strings.ToLower(library)
			for h := range habits {
				if !habits[h].matches(lower) {
					continue
				}
				if tallies[o] == nil {
					tallies[o] = map[int]*tally{}
				}
				t := tallies[o][h]
				if t == nil {
					t = &tally{libraries: map[string]int{}}
					tallies[o][h] = t
				}
				if !hit[h] {
					hit[h] = true
					t.files++
				}
				t.libraries[library]++
				break
			}
		}
	}
	for o, found := range tallies {
		files := v.Nodes[o].Files
		floor := (files*25 + 99) / 100
		if files > 6 && floor < 2 {
			floor = 2
		}
		for h, t := range found {
			if t.files < floor {
				continue
			}
			names := make([]string, 0, len(t.libraries))
			for name := range t.libraries {
				names = append(names, name)
			}
			sort.Slice(names, func(a, b int) bool {
				if t.libraries[names[a]] != t.libraries[names[b]] {
					return t.libraries[names[a]] > t.libraries[names[b]]
				}
				return names[a] < names[b]
			})
			if len(names) > 3 {
				names = names[:3]
			}
			portraits[o].Speaks = append(portraits[o].Speaks, Speak{What: habits[h].what, Files: t.files, Libraries: names})
		}
		sort.Slice(portraits[o].Speaks, func(a, b int) bool {
			s := portraits[o].Speaks
			if s[a].Files != s[b].Files {
				return s[a].Files > s[b].Files
			}
			return s[a].What < s[b].What
		})
		if len(portraits[o].Speaks) > 3 {
			portraits[o].Speaks = portraits[o].Speaks[:3]
		}
	}
}

// doors finds, per component, what the other components import most.
func (v *View) doors(portraits []Portrait) {
	m := v.model
	if m == nil {
		return
	}
	users := make([]map[string]int, len(v.Nodes))
	for i, targets := range m.Out {
		a := v.owner[i]
		if a < 0 {
			continue
		}
		m.eachImport(i, targets, func(j int32) {
			b := v.owner[j]
			if b < 0 || b == a {
				return
			}
			if users[b] == nil {
				users[b] = map[string]int{}
			}
			users[b][m.imported(j)]++
		})
	}
	for b, found := range users {
		for path, by := range found {
			portraits[b].Doors = append(portraits[b].Doors, Used{Path: path, By: by})
		}
		d := portraits[b].Doors
		sort.Slice(d, func(x, y int) bool {
			if d[x].By != d[y].By {
				return d[x].By > d[y].By
			}
			return d[x].Path < d[y].Path
		})
		if len(d) > 5 {
			portraits[b].Doors = d[:5]
		}
	}
}
