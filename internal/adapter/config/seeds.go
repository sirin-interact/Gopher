package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	structureSeeds = "structure-seeds.structure-sets"
	featureSeeds   = "feature-seeds.features"
)

// seeds puts together what all files say, because each of them may name others. Known names also have places of their own in old files.
func (s *settings) seeds(key string, known ...string) map[string]int64 {
	s.known = append(s.known, setting{key, map[string]int64{}})
	var all map[string]int64
	add := func(name string, v value) {
		word := strings.TrimSpace(v.Value)
		if word == "" || word == byGame {
			return
		}
		seed, err := strconv.ParseInt(word, 10, 64)
		if err != nil {
			s.warnf("%s: %s: %s is not a whole number, so the usual seed is used", v.in.file, v.key, v)
			return
		}
		if all == nil {
			all = map[string]int64{}
		}
		all[name] = seed
	}
	for i := range s.layers {
		l := &s.layers[i]
		if l.keys == nil {
			entries(at(l.root, key), func(name string, n *yaml.Node) {
				id := name
				if !strings.Contains(name, ":") {
					id = "minecraft:" + name
				}
				add(id, value{n, l, key + "." + name})
			})
			continue
		}
		for _, name := range known {
			if v, ok := l.find(key + "." + name); ok {
				add(name, v)
			}
		}
	}
	return all
}

// KeepSeeds writes seeds into the file of one world, where Paper keeps them too. Whatever else is in the file stays.
func (c *Config) KeepSeeds(file string, structures, features map[string]int64) error {
	path := c.path(file)
	document, err := editable(path)
	if err != nil {
		return fmt.Errorf("config: keep the seeds in %s: %w", file, err)
	}
	root := document.Content[0]
	if child(root, "_version") == nil {
		version := worldVersion
		if !atLeast(c.opt.Version, "26.4") {
			version = netherVersion
		}
		root.Content = append([]*yaml.Node{scalar("_version"), integer(int64(version))}, root.Content...)
	}
	for key, seeds := range map[string]map[string]int64{structureSeeds: structures, featureSeeds: features} {
		if len(seeds) == 0 {
			continue
		}
		group := root
		for name := range strings.SplitSeq(key, ".") {
			group = groupIn(group, name)
		}
		for _, name := range slices.Sorted(maps.Keys(seeds)) {
			group.Content = append(group.Content, scalar(name), integer(seeds[name]))
		}
	}
	var text bytes.Buffer
	encoder := yaml.NewEncoder(&text)
	encoder.SetIndent(2)
	if err := errors.Join(encoder.Encode(document), os.MkdirAll(filepath.Dir(path), 0o755)); err != nil {
		return fmt.Errorf("config: keep the seeds in %s: %w", file, err)
	}
	return replaceFile(path, text.String())
}

func integer(n int64) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatInt(n, 10)}
}

func editable(path string) (*yaml.Node, error) {
	var document yaml.Node
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := yaml.Unmarshal(data, &document); err != nil {
		return nil, err
	}
	if document.Kind != yaml.DocumentNode {
		document = yaml.Node{Kind: yaml.DocumentNode, HeadComment: document.HeadComment, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	if document.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("it holds no settings")
	}
	return &document, nil
}

// groupIn returns the group of settings with a name and makes one where there is none.
func groupIn(n *yaml.Node, name string) *yaml.Node {
	group := child(n, name)
	if group == nil || group.Kind != yaml.MappingNode {
		group = &yaml.Node{Kind: yaml.MappingNode}
		n.Content = append(n.Content, scalar(name), group)
	}
	group.Style &^= yaml.FlowStyle
	return group
}
