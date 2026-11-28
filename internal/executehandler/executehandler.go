package executehandler

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"maps"

	"github.com/TechXploreLabs/seristack/internal/config"
	"github.com/TechXploreLabs/seristack/internal/registry"
	"github.com/TechXploreLabs/seristack/internal/shellexecutor"
	"github.com/fatih/color"
)

// Outputs stackname and stack details in dict format

func Stackmap(e []config.Stack) map[string]*config.Stack {
	stackMap := make(map[string]*config.Stack, len(e))
	for i := range e {
		stackMap[e[i].Name] = &e[i]
	}
	return stackMap
}

// Vars override
func MergeMaps(base, override map[string]string) map[string]string {
	result := make(map[string]string)
	maps.Copy(result, base) // copy all base keys first

	for k, v := range override {
		if _, exists := base[k]; exists { // only if key exists in base
			result[k] = v
		}
	}
	return result
}

// Function that call execute stack

func Execute(e *config.Executor, order *[][]string, structoutput bool, varsMap *map[string]string) []*config.Result {
	stackMap := Stackmap(e.Config.Stacks)
	var consolidatedresult []*config.Result
	for _, batch := range *order {
		var wg sync.WaitGroup
		resultChan := make(chan *config.Result, len(batch))
		for _, stackName := range batch {
			wg.Add(1)
			stack := stackMap[stackName]
			go func(stack *config.Stack, structoutput bool) {
				defer wg.Done()
				if varsMap != nil {
					stack.Vars = MergeMaps(stack.Vars, *varsMap)
				}
				result := ExecuteStack(e, stack, structoutput)
				if e.Registry != nil {
					registry.Set(e.Registry, stack.Name, result)
					registry.Delete(e.Registry, stack.DiscardOutput)
				}
				resultChan <- result
			}(stack, structoutput)
		}
		wg.Wait()
		close(resultChan)
		batchFailed := false
		for result := range resultChan {
			if structoutput {
				consolidatedresult = append(consolidatedresult, result)
			} else {
				printResult(result)
			}
			if !result.Success && !result.ContinueOnError {
				batchFailed = true
			}
		}
		if batchFailed {
			break
		}
	}
	if structoutput {
		return consolidatedresult
	}
	return nil
}

// Function for executing stack

func ExecuteStack(e *config.Executor, stack *config.Stack, structoutput bool) *config.Result {
	start := time.Now()
	if err := ValidateStackVars(stack); err != nil {
		if !structoutput {
			color.Red("\nstack: %s\nvalidation_error: %s\n", stack.Name, err.Error())
		}
		return &config.Result{
			Name:            stack.Name,
			Success:         false,
			Error:           err.Error(),
			Duration:        time.Since(start),
			ContinueOnError: false,
		}
	}

	result := shellexecutor.ExecuteShell(e, stack)
	result.Duration = time.Since(start)
	return result
}

func printResult(result *config.Result) {
	fmt.Printf(`
stack: %s
continueOnError: %t
duration: %.2fs
success: %t
output:
`, result.Name, result.ContinueOnError, result.Duration.Seconds(), result.Success)

	if result.Error == "" {
		for _, line := range strings.Split(strings.TrimSpace(result.Output), "\n") {
			color.Green(" %s\n", line)
		}
		color.Green("\n")
		return
	}

	for _, line := range strings.Split(strings.TrimSpace(result.Output), "\n") {
		color.Yellow(" %s\n", line)
	}
	color.Yellow("\n")

	color.Red("\nerror:\n")

	for _, line := range strings.Split(strings.TrimSpace(result.Error), "\n") {
		color.Red(" %s\n", line)
	}
	color.Red("\n")
}

func ValidateStackVars(stack *config.Stack) error {
	if stack == nil || len(stack.VarRules) == 0 {
		return nil
	}

	for varName, rule := range stack.VarRules {
		value, ok := stack.Vars[varName]
		if !ok {
			return fmt.Errorf("variable validation failed: variable '%s' is required", varName)
		}
		trimmedValue := strings.TrimSpace(value)

		if trimmedValue == "" {
			return fmt.Errorf("variable validation failed: value for variable '%s' is required", varName)
		}

		if trimmedValue != "null" {
			if len(rule.AllowedValue) > 0 {
				if !slices.Contains(rule.AllowedValue, value) {
					if rule.Sensitive {
						return fmt.Errorf("variable validation failed for '%s'", varName)
					}
					return fmt.Errorf("variable validation failed for '%s': value '%s' must be one of %v", varName, value, rule.AllowedValue)
				}
			}

			if len(rule.DeniedValue) > 0 {
				if slices.Contains(rule.DeniedValue, value) {
					if rule.Sensitive {
						return fmt.Errorf("variable validation failed for '%s'", varName)
					}
					return fmt.Errorf("variable validation failed for '%s': value '%s' is denied", varName, value)
				}
			}

			if strings.TrimSpace(rule.AllowedRegex) != "" {
				pattern, err := extractRegexPattern(rule.AllowedRegex)
				if err != nil {
					if rule.Sensitive {
						return fmt.Errorf("variable validation failed for '%s'", varName)
					}
					return fmt.Errorf("variable validation failed for '%s': %w", varName, err)
				}
				re, err := regexp.Compile(pattern)
				if err != nil {
					if rule.Sensitive {
						return fmt.Errorf("variable validation failed for '%s'", varName)
					}
					return fmt.Errorf("variable validation failed for '%s': invalid allowed_regex '%s': %w", varName, pattern, err)
				}
				if !re.MatchString(value) {
					if rule.Sensitive {
						return fmt.Errorf("variable validation failed for '%s'", varName)
					}
					return fmt.Errorf("variable validation failed for '%s': value '%s' does not match allowed_regex '%s'", varName, value, pattern)
				}
			}

			if strings.TrimSpace(rule.DeniedRegex) != "" {
				pattern, err := extractRegexPattern(rule.DeniedRegex)
				if err != nil {
					if rule.Sensitive {
						return fmt.Errorf("variable validation failed for '%s'", varName)
					}
					return fmt.Errorf("variable validation failed for '%s': %w", varName, err)
				}
				re, err := regexp.Compile(pattern)
				if err != nil {
					if rule.Sensitive {
						return fmt.Errorf("variable validation failed for '%s'", varName)
					}
					return fmt.Errorf("variable validation failed for '%s': invalid denied_regex '%s': %w", varName, pattern, err)
				}
				if re.MatchString(value) {
					if rule.Sensitive {
						return fmt.Errorf("variable validation failed for '%s'", varName)
					}
					return fmt.Errorf("variable validation failed for '%s': value '%s' matches denied_regex '%s'", varName, value, pattern)
				}
			}
		}
	}

	return nil
}

func extractRegexPattern(regexRule string) (string, error) {
	regexRule = strings.TrimSpace(regexRule)
	if !strings.HasPrefix(regexRule, "regex(") || !strings.HasSuffix(regexRule, ")") {
		return "", fmt.Errorf("invalid regex rule '%s': expected regex(...) format", regexRule)
	}

	pattern := strings.TrimPrefix(regexRule, "regex(")
	pattern = strings.TrimSuffix(pattern, ")")
	pattern = strings.TrimSpace(pattern)
	pattern = strings.Trim(pattern, "\"")
	pattern = strings.Trim(pattern, "'")
	if pattern == "" {
		return "", fmt.Errorf("invalid regex rule '%s': empty pattern", regexRule)
	}
	return pattern, nil
}
