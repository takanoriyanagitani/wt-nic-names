package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"sync"

	. "github.com/takanoriyanagitani/wt-nic-names/util"
	"github.com/tetratelabs/wazero"
	wa "github.com/tetratelabs/wazero/api"
)

const (
	ecodeOk int = 0

	ecodeInterfacesGetFailure = 1
	ecodeInterfacesUnknown    = 2

	ecodeIfacesPrintErr = 3
)

var (
	ErrWasmPathUnknown error = errors.New("wasm path unknown")

	ErrInvalidMain error = errors.New("wasm main fn invalid")

	ErrInvalidRef error = errors.New("invalid ref")
)

func GetWasmPathFromEnvVar() IO[string] {
	return func(_ context.Context) (string, error) {
		path, defined := os.LookupEnv("ENV_WASM_PATH")
		if !defined {
			return "", ErrWasmPathUnknown
		}

		return path, nil
	}
}

func FilenameToBytesLimited(limit int64) func(string) IO[[]byte] {
	return func(filename string) IO[[]byte] {
		return func(_ context.Context) ([]byte, error) {
			file, err := os.Open(filename)
			if nil != err {
				return nil, err
			}
			defer func() {
				_ = file.Close()
			}()

			limited := &io.LimitedReader{
				N: limit,
				R: file,
			}

			return io.ReadAll(limited)
		}
	}
}

const WasmByteSizeLimitDefault int64 = 1048576

func FilenameToBytesDefault(filename string) IO[[]byte] {
	return FilenameToBytesLimited(WasmByteSizeLimitDefault)(filename)
}

type Interfaces []net.Interface

type IfacesContainer map[uintptr]Interfaces

func (c IfacesContainer) Len() int64 { return int64(len(c)) }

func (c IfacesContainer) PrintAllNames(ref uintptr) error {
	ifaces, found := c[ref]
	if !found {
		return ErrInvalidRef
	}

	for _, iface := range ifaces {
		var name string = iface.Name
		_, e := fmt.Println(name)
		if nil != e {
			return e
		}
	}

	return nil
}

//nolint:gochecknoglobals
var GetIfacesContainer func() IfacesContainer = sync.OnceValue(
	func() IfacesContainer {
		return map[uintptr]Interfaces{}
	},
)

func ioNetInterfaces(ctx context.Context, stack []uint64) {
	var icont IfacesContainer = GetIfacesContainer()
	var ifaces int64 = icont.Len()
	if 10 < ifaces {
		panic("too many items")
	}

	nics, err := net.Interfaces()
	if nil != err {
		panic(err)
	}

	var ref uintptr = uintptr(ifaces)

	icont[ref] = nics

	stack[0] = wa.EncodeExternref(ref)
	stack[1] = wa.EncodeI32(int32(ecodeOk))

	if len(GetIfacesContainer()) == 0 {
		panic("unexpected empty")
	}
}

func netInterfacesCount(ctx context.Context, stack []uint64) {
	var arg0 uint64 = stack[0]
	var ref uintptr = wa.DecodeExternref(arg0)
	var icont IfacesContainer = GetIfacesContainer()
	ifaces, found := icont[ref]
	if !found {
		stack[0] = wa.EncodeI64(0)
		stack[1] = wa.EncodeI32(int32(ecodeInterfacesUnknown))
		return
	}

	var cnt int = len(ifaces)

	stack[0] = wa.EncodeI64(int64(cnt))
	stack[1] = wa.EncodeI32(int32(ecodeOk))
}

func ioNetInterfacesPrintAll(ctx context.Context, stack []uint64) {
	var arg0 uint64 = stack[0]
	var ref uintptr = wa.DecodeExternref(arg0)
	var icont IfacesContainer = GetIfacesContainer()
	err := icont.PrintAllNames(ref)
	if nil != err {
		stack[0] = wa.EncodeI32(int32(ecodeIfacesPrintErr))
		return
	}

	stack[0] = wa.EncodeI32(int32(ecodeOk))
}

func instantiateHostModule(ctx context.Context, r wazero.Runtime) error {
	_, err := r.
		NewHostModuleBuilder("env").
		NewFunctionBuilder().
		WithGoFunction(
			wa.GoFunc(ioNetInterfaces),
			[]wa.ValueType{},
			[]wa.ValueType{
				wa.ValueTypeExternref,
				wa.ValueTypeI32,
			},
		).Export("io_net_interfaces").
		NewFunctionBuilder().
		WithGoFunction(
			wa.GoFunc(netInterfacesCount),
			[]wa.ValueType{wa.ValueTypeExternref},
			[]wa.ValueType{
				wa.ValueTypeI64,
				wa.ValueTypeI32,
			},
		).Export("net_interfaces_count").
		NewFunctionBuilder().
		WithGoFunction(
			wa.GoFunc(ioNetInterfacesPrintAll),
			[]wa.ValueType{wa.ValueTypeExternref},
			[]wa.ValueType{wa.ValueTypeI32},
		).Export("io_net_interfaces_print_all").
		Instantiate(ctx)
	return err
}

func sub() IO[Void] {
	return func(ctx context.Context) (Void, error) {
		var wrtm wazero.Runtime = wazero.NewRuntime(ctx)
		defer func() {
			_ = wrtm.Close(ctx)
		}()

		err := instantiateHostModule(ctx, wrtm)
		if nil != err {
			return Empty, err
		}

		var wcfg wazero.ModuleConfig = wazero.NewModuleConfig()

		var iwpath IO[string] = GetWasmPathFromEnvVar()
		var ibytes IO[[]byte] = Bind(
			iwpath,
			FilenameToBytesDefault,
		)
		var icompiled IO[wazero.CompiledModule] = Bind(
			ibytes,
			func(wasm []byte) IO[wazero.CompiledModule] {
				return func(ctx context.Context) (wazero.CompiledModule, error) {
					return wrtm.CompileModule(ctx, wasm)
				}
			},
		)
		var imodule IO[wa.Module] = Bind(
			icompiled,
			func(cmdl wazero.CompiledModule) IO[wa.Module] {
				return func(ctx context.Context) (wa.Module, error) {
					return wrtm.InstantiateModule(
						ctx,
						cmdl,
						wcfg,
					)
				}
			},
		)
		var ifinal IO[Void] = Bind(
			imodule,
			func(mdl wa.Module) IO[Void] {
				return func(ctx context.Context) (Void, error) {
					var mainFn wa.Function = mdl.ExportedFunction("io_main")
					if nil == mainFn {
						return Empty, ErrInvalidMain
					}

					_, err := mainFn.Call(ctx)
					return Empty, err
				}
			},
		)
		return ifinal(ctx)
	}
}

func main() {
	var ivoid IO[Void] = sub()
	_, err := ivoid(context.Background())
	if nil != err {
		log.Printf("%v\n", err)
	}
}
