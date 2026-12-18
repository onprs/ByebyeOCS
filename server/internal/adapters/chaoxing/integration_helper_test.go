//go:build integration

package chaoxing

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/onprs/ByebyeOCS-Chaoxing/chaoxingtest"
)

const (
	workCourseID    = "101"
	workClassID     = "202"
	workCPI         = "303"
	workChapterID   = "5001"
	workJobSuffix   = "62df20e345ff464d9bbe4ea021025cc5"
	workJobID       = "work-" + workJobSuffix
	workAnswerID    = "90001"
	workPaperHash   = "cd8c29480d9c16f5a675e8c2c459245c"
	workRelationID  = "11020928"
	workSubmitToken = "5219a574b7571639ea6b9770bbc23da2"
)

func encodeTestSession(t *testing.T) []byte {
	t.Helper()
	return chaoxingtest.EncodeSession(t, Session{
		Cookies:    []Cookie{{Name: "UID", Value: "opaque", Domain: "127.0.0.1", Path: "/", Secure: true}},
		UserAgent:  "integration-test-agent",
		Authorized: true,
	})
}

func testAdapter(t *testing.T, server *httptest.Server) *Platform {
	t.Helper()
	opts := Options{
		ReadOnlyEnabled: true,
		RequestInterval: 50 * time.Millisecond,
		Endpoints: Endpoints{
			CourseList: server.URL + "/courselist",
			Catalog:    server.URL + "/catalog",
			Cards:      server.URL + "/cards",
		},
	}
	opts.AllowedHosts = []string{"127.0.0.1"}
	inner, err := chaoxingtest.NewPlatform(t, opts, func(jar http.CookieJar) *http.Client {
		return &http.Client{Jar: jar, Transport: server.Client().Transport}
	})
	if err != nil {
		t.Fatal(err)
	}
	return &Platform{inner: inner}
}

type workFixture struct {
	t            *testing.T
	server       *httptest.Server
	mu           sync.Mutex
	pageHTML     string
	submitBody   string
	postCount    int
	workGetCount int
	quizCookie   string
	image1       []byte
	image2       []byte
}

func newWorkFixture(t *testing.T) *workFixture {
	t.Helper()
	fixture := &workFixture{
		t:          t,
		pageHTML:   integrationWorkPageHTML(),
		submitBody: `{"status":true,"msg":"success!"}`,
		image1:     integrationPNG(t, 2, 2),
		image2:     integrationPNG(t, 3, 2),
	}
	fixture.server = httptest.NewTLSServer(http.HandlerFunc(fixture.handle))
	t.Cleanup(fixture.server.Close)
	return fixture
}

func (f *workFixture) platform(t *testing.T, studyURL string) *Platform {
	t.Helper()
	opts := Options{
		ReadOnlyEnabled: true,
		RequestInterval: 50 * time.Millisecond,
		Endpoints: Endpoints{
			CourseList: f.server.URL + "/courselist",
			Catalog:    f.server.URL + "/catalog",
			Cards:      f.server.URL + "/cards",
			Study:      studyURL,
			Work:       f.server.URL + "/work",
			WorkSubmit: f.server.URL + "/submit",
		},
	}
	opts.AllowedHosts = []string{"127.0.0.1"}
	opts.Timeout = 2 * time.Second
	inner, err := chaoxingtest.NewPlatform(t, opts, func(jar http.CookieJar) *http.Client {
		return &http.Client{Jar: jar, Transport: f.server.Client().Transport, Timeout: 2 * time.Second}
	})
	if err != nil {
		t.Fatal(err)
	}
	return &Platform{inner: inner}
}

func (f *workFixture) handle(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/work":
		f.mu.Lock()
		f.workGetCount++
		csrf := f.workGetCount
		f.quizCookie = strconv.Itoa(csrf)
		cookie := f.quizCookie
		page := strings.ReplaceAll(f.pageHTML, "__CSRF__", strconv.Itoa(csrf))
		f.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "quiz", Value: cookie, Path: "/"})
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, page)
	case "/submit":
		cookie, _ := r.Cookie("quiz")
		f.mu.Lock()
		f.postCount++
		rejected := cookie == nil || cookie.Value != f.quizCookie
		body := f.submitBody
		f.mu.Unlock()
		if rejected {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, body)
	case "/img/1.png", "/img/2.png":
		cookie, _ := r.Cookie("quiz")
		f.mu.Lock()
		if cookie == nil || cookie.Value != f.quizCookie {
			f.mu.Unlock()
			w.WriteHeader(http.StatusForbidden)
			return
		}
		img := f.image1
		if r.URL.Path == "/img/2.png" {
			img = f.image2
		}
		f.mu.Unlock()
		w.Header().Set("Content-Type", "image/png")
		w.Write(img)
	default:
		http.NotFound(w, r)
	}
}

func integrationPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func integrationWorkPageHTML() string {
	return `<html><head><title>章节测验</title></head><body>
<h1>章节测验</h1>
<form id="form1" action="/mooc-ans/work/addStudentWorkNew" method="post">
<input type="hidden" name="courseId" value="` + workCourseID + `">
<input type="hidden" name="classId" value="` + workClassID + `">
<input type="hidden" name="api" value="1">
<input type="hidden" id="workAnswerId" name="workAnswerId" value="` + workAnswerID + `">
<input type="hidden" id="totalQuestionNum" name="totalQuestionNum" value="` + workPaperHash + `">
<input type="hidden" id="fullScore" name="fullScore" value="100.0">
<input type="hidden" name="knowledgeid" value="` + workChapterID + `">
<input type="hidden" name="oldSchoolId" value="">
<input type="hidden" id="oldWorkId" name="oldWorkId" value="` + workJobSuffix + `">
<input type="hidden" name="jobid" value="` + workJobID + `">
<input type="hidden" id="workRelationId" name="workRelationId" value="` + workRelationID + `">
<input type="hidden" name="enc" value="">
<input type="hidden" id="enc_work" name="enc_work" value="` + workSubmitToken + `">
<input type="hidden" name="userId" value="7001">
<input type="hidden" name="pyFlag" value="1">
<input type="hidden" name="rd" value="__CSRF__">
<input type="hidden" name="_edt" value="__CSRF__">
<input type="hidden" name="tiankongsize110004" value="2">
<div class="questionLi singleQuesId" data="110001" id="question110001">
  <div class="TiMu" data="0">
    <input type="hidden" name="answertype110001" value="0">
    <div class="Zy_TItle"><div class="clearfix"><i class="fl">1</i><div class="fl"><span class="newZy_TItle">[单选题]</span>单选题题干<img src="/img/1.png"></div></div></div>
    <ul class="stem_answer clearfix">
      <li class="clearfix"><input type="radio" name="answer110001" value="A"><span class="num_option" data="A">A</span><a class="fl after">甲</a></li>
      <li class="clearfix"><input type="radio" name="answer110001" value="B"><span class="num_option" data="B">B</span><div class="answer_p">乙</div></li>
    </ul>
  </div>
</div>
<div class="questionLi singleQuesId" data="110002" id="question110002">
  <div class="TiMu" data="1">
    <div class="Zy_TItle"><div class="clearfix"><i class="fl">2</i><div class="fl"><span class="newZy_TItle">[多选题]</span>多选题题干</div></div></div>
    <div class="stem_answer">
      <div class="answerBg"><span class="num_option_dx" data="A">A</span><div class="answer_p">甲</div></div>
      <div class="answerBg"><span class="num_option_dx" data="B">B</span><div class="answer_p">乙</div></div>
      <div class="answerBg"><span class="num_option_dx" data="C">C</span><div class="answer_p">丙<img src="/img/2.png"></div></div>
    </div>
  </div>
</div>
<div class="questionLi singleQuesId" data="110003" id="question110003">
  <div class="TiMu" data="3">
    <div class="Zy_TItle"><div class="clearfix"><i class="fl">3</i><div class="fl"><span class="newZy_TItle">[判断题]</span>判断题题干</div></div></div>
    <ul class="stem_answer clearfix">
      <li class="clearfix"><input type="radio" name="answer110003" value="true"><span class="after">正确</span></li>
      <li class="clearfix"><input type="radio" name="answer110003" value="false"><span class="after">错误</span></li>
    </ul>
  </div>
</div>
<div class="questionLi singleQuesId" data="110004" id="question110004">
  <div class="TiMu" data="2">
    <div class="Zy_TItle"><div class="clearfix"><i class="fl">4</i><div class="fl"><span class="newZy_TItle">[填空题]</span>填空题题干</div></div></div>
    <div class="stem_answer">
      <div class="Answer"><input type="text" name="answer1100041" value=""></div>
      <div class="Answer"><input type="text" name="answer1100042" value=""></div>
    </div>
  </div>
</div>
<div class="questionLi singleQuesId" data="110005" id="question110005">
  <div class="TiMu" data="4">
    <div class="Zy_TItle"><div class="clearfix"><i class="fl">5</i><div class="fl"><span class="newZy_TItle">[简答题]</span>简答题题干</div></div></div>
    <textarea name="answer110005"></textarea>
  </div>
</div>
</form>
</body></html>`
}
