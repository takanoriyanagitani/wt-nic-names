(module

	(import "env" "io_net_interfaces"
		(func $io_net_interfaces (result externref i32)))

	(import "env" "net_interfaces_count"
		(func $net_interfaces_count (param externref) (result i64 i32)))

	(import "env" "io_net_interfaces_print_all"
		(func $io_net_interfaces_print_all (param externref) (result i32)))

	(func $io_main (export "io_main")
	  (local $ifaces externref)
	  (local $ret    i32)

	  (local $cnt i64)

		call $io_net_interfaces local.set $ret local.set $ifaces
		local.get $ret i32.const 0 i32.ne if
			unreachable
		end

		local.get $ifaces call $net_interfaces_count local.set $ret local.set $cnt
		local.get $ret i32.const 0 i32.ne if
			unreachable
		end

		local.get $ifaces call $io_net_interfaces_print_all local.set $ret
		local.get $ret i32.const 0 i32.ne if
			unreachable
		end
	)

)
