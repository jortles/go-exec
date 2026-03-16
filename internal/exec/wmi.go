//go:build windows

package exec

import (
	"fmt"
	"os"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

func RunWMI(opts Options) error {
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}

	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		return fmt.Errorf("CoInitializeEx: %w", err)
	}
	defer ole.CoUninitialize()

	namespace := `\\` + opts.Target + `\root\cimv2`

	// Build SWbemLocator and connect
	locatorUnk, err := oleutil.CreateObject("WbemScripting.SWbemLocator")
	if err != nil {
		return fmt.Errorf("create SWbemLocator: %w", err)
	}
	locator, err := locatorUnk.QueryInterface(ole.IID_IDispatch)
	locatorUnk.Release()
	if err != nil {
		return fmt.Errorf("QueryInterface SWbemLocator: %w", err)
	}
	defer locator.Release()

	// ConnectServer(strNetworkResource, strUser, strPassword, ...)
	var svcVar *ole.VARIANT
	if opts.Username != "" && opts.Password != "" {
		svcVar, err = oleutil.CallMethod(locator, "ConnectServer",
			namespace,
			opts.Username,
			opts.Password,
		)
	} else {
		svcVar, err = oleutil.CallMethod(locator, "ConnectServer", namespace)
	}
	if err != nil {
		return fmt.Errorf("ConnectServer %s: %w", namespace, err)
	}
	svc := svcVar.ToIDispatch()
	defer svc.Release()

	// Get Win32_Process class object
	processClassVar, err := oleutil.CallMethod(svc, "Get", "Win32_Process")
	if err != nil {
		return fmt.Errorf("get Win32_Process: %w", err)
	}
	processClass := processClassVar.ToIDispatch()
	defer processClass.Release()

	// Get the Create method's InParameters class via Methods_.Item("Create").InParameters
	methodsVar, err := oleutil.GetProperty(processClass, "Methods_")
	if err != nil {
		return fmt.Errorf("get Methods_: %w", err)
	}
	methods := methodsVar.ToIDispatch()
	defer methods.Release()

	createMethodVar, err := oleutil.CallMethod(methods, "Item", "Create")
	if err != nil {
		return fmt.Errorf("get Create method: %w", err)
	}
	createMethod := createMethodVar.ToIDispatch()
	defer createMethod.Release()

	inParamsClassVar, err := oleutil.GetProperty(createMethod, "InParameters")
	if err != nil {
		return fmt.Errorf("get InParameters: %w", err)
	}
	inParamsClass := inParamsClassVar.ToIDispatch()
	defer inParamsClass.Release()

	// Spawn an instance of the InParameters class and set CommandLine
	inParamsInstVar, err := oleutil.CallMethod(inParamsClass, "SpawnInstance_")
	if err != nil {
		return fmt.Errorf("SpawnInstance_ InParameters: %w", err)
	}
	inParamsInst := inParamsInstVar.ToIDispatch()
	defer inParamsInst.Release()

	if _, err := oleutil.PutProperty(inParamsInst, "CommandLine", opts.Command); err != nil {
		return fmt.Errorf("set CommandLine: %w", err)
	}

	// ExecMethod on Win32_Process path
	resultVar, err := oleutil.CallMethod(svc, "ExecMethod",
		"Win32_Process",
		"Create",
		inParamsInst,
	)
	if err != nil {
		return fmt.Errorf("ExecMethod Win32_Process.Create: %w", err)
	}
	result := resultVar.ToIDispatch()
	defer result.Release()

	retValVar, err := oleutil.GetProperty(result, "ReturnValue")
	if err != nil {
		return fmt.Errorf("get ReturnValue: %w", err)
	}

	pidVar, _ := oleutil.GetProperty(result, "ProcessId")

	if retValVar.Val != 0 {
		return fmt.Errorf("Win32_Process.Create returned error code %d", retValVar.Val)
	}

	fmt.Fprintf(out, "[+] WMI process created on %s — PID: %v\n", opts.Target, pidVar.Val)
	return nil
}
