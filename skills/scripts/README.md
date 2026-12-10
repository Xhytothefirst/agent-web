# scripts

得物比价流水线的 Python 脚本。依赖由**系统 Python** 管理，本目录不是 uv 项目（无 `pyproject.toml` / `uv.lock` / `.venv`）。

## 安装依赖

Python 版本见 `.python-version` / 仓库根 `mise.toml`（3.14.11）。两种方式等价，任选其一（都装进系统 Python）：

**方式一：原生 pip**

```bash
pip install -r requirements.txt
```

**方式二：uv pip**

```bash
uv pip install --system -r requirements.txt
# 系统 Python 为 EXTERNALLY-MANAGED（如 Homebrew / distro 官方包）时追加：
# --break-system-packages
```

`--system` 不能省略，否则 uv 会去当前目录找项目环境（本目录没有 `pyproject.toml`，会报错或用错解释器）。

### 卸载依赖

**原生 pip**

```bash
pip uninstall -y -r requirements.txt
```

**uv pip**

```bash
uv pip uninstall --system -r requirements.txt
```

注意 `pandas` / `uiautomator2` 会连带留下传递依赖（numpy、requests、adbutils、pillow 等），要彻底清理需一个个单独卸载。

## 依赖分工

| 脚本 | 依赖 |
| --- | --- |
| `prepare_source.py` | pandas, openpyxl（读 xlsx） |
| `collect_dewu_prices.py` | uiautomator2, lxml |
| `count_data.py` | 无（纯标准库，供 Go 后端直接 exec） |
| `build_profit_data.py` / `jsonl_checkpoint.py` / `row_window.py` | 无 |

## 用法

见上级 `../SKILL.md`。测试：

```bash
python -m unittest discover -s tests -v
```
