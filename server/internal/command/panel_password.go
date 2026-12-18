package command

import (
	"encoding/json"
	"flag"
	"io"
	"os"
	"strings"

	"github.com/onprs/ByebyeOCS/server/internal/platform/fault"
	tikuconfig "github.com/onprs/ByebyeOCS/server/internal/tiku/config"
	tikupanel "github.com/onprs/ByebyeOCS/server/internal/tiku/panel"
)

// generatePanelPassword 从私密文件或标准输入读取题库面板维护密码并写入 0600 bcrypt 哈希文件。
func generatePanelPassword(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("panel-password", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	output := flags.String("out", "", "新密码哈希文件路径")
	passwordFile := flags.String("password-file", "", "权限为 0600 的密码输入文件；省略时从标准输入读取")
	if err := flags.Parse(args); err != nil {
		return fault.New("command_invalid", "用法：byebyeocs panel-password -out 路径 [-password-file 私密文件]")
	}
	if *output == "" || flags.NArg() != 0 {
		return fault.New("command_invalid", "用法：byebyeocs panel-password -out 路径 [-password-file 私密文件]")
	}
	var password string
	if *passwordFile != "" {
		value, err := tikuconfig.ReadSecretFile(*passwordFile)
		if err != nil {
			return fault.New("command_invalid", "密码输入文件不可用")
		}
		password = value
	} else {
		data, err := io.ReadAll(io.LimitReader(os.Stdin, 1025))
		if err != nil {
			return fault.New("command_invalid", "无法读取维护密码")
		}
		password = strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	}
	hash, err := tikupanel.HashPassword(password)
	if err != nil {
		return fault.New("validation_failed", err.Error())
	}
	file, err := os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fault.New("config_invalid", "无法创建密码哈希文件；请使用尚不存在的文件路径")
	}
	if _, err := io.WriteString(file, hash+"\n"); err != nil {
		_ = file.Close()
		_ = os.Remove(*output)
		return fault.New("config_invalid", "无法保存密码哈希文件")
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(*output)
		return fault.New("config_invalid", "无法保存密码哈希文件")
	}
	return json.NewEncoder(stdout).Encode(map[string]string{"status": "ok", "output": *output})
}
