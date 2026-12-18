// Программа только для прогрева кэша сборки Go при сборке образа go-judge:
// импортирует пакеты стандартной библиотеки, которые обычно нужны решениям,
// чтобы они уже лежали собранными в кэше. В репозитории не компилируется
// (лежит вне Go-модулей), в образ копируется Dockerfile'ом.
package main

import (
	"bufio"
	"bytes"
	"container/heap"
	"container/list"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"math/big"
	"math/bits"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var _ = []any{
	bufio.NewReader, bytes.NewBuffer, heap.Init, list.New, errors.New, io.ReadAll,
	maps.Keys[map[int]int], math.Abs, big.NewInt, bits.Len, regexp.MustCompile,
	slices.Sort[[]int], sort.Ints, strconv.Itoa, strings.Fields, time.Now,
	unicode.IsLetter, utf8.RuneLen,
}

func main() { fmt.Fprintln(os.Stdout) }
