package architecture

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestImpactTypeScriptSignatures(t *testing.T) {
	for _, tc := range []struct {
		label, file, before, after string
		changed                    bool
	}{
		{"local alias", "a.ts", "export {Local as Public}; interface Local {x:number}", "export interface Public {x:number}", false},
		{"local default", "a.ts", "const a = (x:string)=>x; export default a", "const b = (x:number)=>x; export default b", true},
		{"positional name", "a.ts", "export function read(key:string):string {return key}", "export function read(name:string):string {return name}", false},
		{"parameter optional", "a.ts", "export function read(key:string){}", "export function read(key?:string){}", true},
		{"interface formatting", "a.ts", "export interface A { read(): string; key?:string }", "export interface A { /* note */ read():string, key?: string; }", false},
		{"optional property", "a.ts", "export interface A { key?: string }", "export interface A { key:string }", true},
		{"plain TS cast", "a.ts", "export function read(x: unknown){return <string>x}", "export function read(x: unknown) {return String(x)}", false},
		{"default TSX", "a.tsx", "export default function App(){return <b/>}", "export default function Page(){return <p>Hi</p>}", false},
		{"arrow TSX", "a.tsx", "export const App=(x: Props)=><b/>", "export const App=(x: Props)=><a/>", false},
		{"arrow type", "a.ts", "export const read=(x: string):string => x", "export const read=(x: string):number => 1", true},
		{"alias", "a.ts", "export type Result<T> = T | null", "export type Result<T> = T | undefined", true},
		{"ambient", "a.d.ts", "export declare function read():string;", "export declare function read():number;", true},
		{"overloads", "a.ts", "export function get(x:string):number; export function get(x:any){return 1}", "export function get(x:number):number; export function get(x:any){return 1}", true},
		{"merged interfaces", "a.ts", "export interface A{x:string} export interface A{y:number}", "export interface A{x:number} export interface A{y:number}", true},
		{"default arrow", "a.ts", "export default (x: string) => x", "export default (x: number) => x", true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			before, after := declarations{}, declarations{}
			require.True(t, before.readTypeScript(tc.file, []byte(tc.before)))
			require.True(t, after.readTypeScript(tc.file, []byte(tc.after)))
			require.Len(t, before, 1)
			require.Len(t, after, 1)
			changes := typeScriptAPI.compare("base", before, after, nil)
			if !tc.changed {
				require.Empty(t, changes)
				return
			}
			require.Len(t, changes, 1)
			require.Equal(t, "changed", changes[0].Change)
		})
	}
}
